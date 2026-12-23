// Package config loads a LogtoConfig document the way a reviewer reads it: strictly (an unknown key is an error, with
// its path), with ${name} variables replaced from spec.variables only, and with every fromFile / fromDir resolved
// relative to the document. Validate then applies the schema rules no Logto call should be needed to catch.
package config

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/getkin/kin-openapi/openapi3"
	yamlv3 "go.yaml.in/yaml/v3"
	"sigs.k8s.io/yaml"

	"github.com/Aliud-Corp/logto-operator/api/v1alpha1"
	"github.com/Aliud-Corp/logto-operator/internal/logto/openapi"
)

// Document is a loaded LogtoConfig and the directory its relative paths resolve against.
type Document struct {
	Config *v1alpha1.LogtoConfig
	Dir    string
}

// Load reads, interpolates, strictly decodes and resolves the document at path. It does not validate: call Validate.
func Load(path string) (*Document, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Read(raw, path, filepath.Dir(path))
}

// Read is Load on a document already read: name prefixes its errors, and its relative files resolve against dir
// (the working directory for a document read on stdin).
func Read(raw []byte, name, dir string) (*Document, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	cfg, err := Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if err := resolveFiles(cfg, osFiles(dir)); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return &Document{Config: cfg, Dir: dir}, nil
}

// Parse turns YAML (or JSON) into a LogtoConfig: variables interpolated, unknown fields refused, then every rule of
// the generated JSON Schema checked on the document as written (what the CRD refuses: required fields, patterns,
// enums, minimums), all violations at once. Files are not read. The rules across fields are Validate's.
func Parse(raw []byte) (*v1alpha1.LogtoConfig, error) {
	if err := oneDocument(raw); err != nil {
		return nil, err
	}
	js, err := yaml.YAMLToJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("not YAML: %w", err)
	}
	var tree any
	if err := json.Unmarshal(js, &tree); err != nil {
		return nil, fmt.Errorf("not a document: %w", err)
	}
	root, ok := tree.(map[string]any)
	if !ok {
		return nil, errors.New("the document is not an object")
	}
	if err := interpolate(root); err != nil {
		return nil, err
	}
	if errs := unknownFields(root, typeOfConfig, ""); len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	if root["apiVersion"] != v1alpha1.GroupVersion.String() || root["kind"] != v1alpha1.Kind {
		return nil, fmt.Errorf("apiVersion/kind is %q/%q, want %q/%q", root["apiVersion"], root["kind"], v1alpha1.GroupVersion.String(), v1alpha1.Kind)
	}
	if errs := schemaRules(root); len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	js, err = json.Marshal(root)
	if err != nil {
		return nil, err
	}
	var cfg v1alpha1.LogtoConfig
	if err := json.Unmarshal(js, &cfg); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	if want := v1alpha1.GroupVersion.String(); cfg.APIVersion != want || cfg.Kind != v1alpha1.Kind {
		return nil, fmt.Errorf("apiVersion/kind is %q/%q, want %q/%q", cfg.APIVersion, cfg.Kind, want, v1alpha1.Kind)
	}
	return &cfg, nil
}

var varPattern = regexp.MustCompile(`\$\$\{|\$\{([^}]*)\}`)

// oneDocument refuses a YAML stream of several documents: the YAML to JSON conversion would keep the first one and
// drop the others silently. Empty documents (a leading or trailing ---) do not count.
func oneDocument(raw []byte) error {
	dec := yamlv3.NewDecoder(bytes.NewReader(raw))
	n := 0
	for {
		var node yamlv3.Node
		err := dec.Decode(&node)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("not YAML: %w", err)
		}
		if len(node.Content) > 0 && node.Content[0].Tag != "!!null" {
			n++
		}
	}
	if n > 1 {
		return fmt.Errorf("a stream of %d documents: logtoctl reads one document, a single LogtoConfig", n)
	}
	return nil
}

// interpolate replaces ${name} in every string under spec (except spec.variables itself) with spec.variables[name].
// $${ writes a literal ${. An unknown or malformed name is an error naming the field.
func interpolate(root map[string]any) error {
	spec, _ := root["spec"].(map[string]any)
	if spec == nil {
		return nil
	}
	vars := map[string]string{}
	if raw, ok := spec["variables"].(map[string]any); ok {
		for k, v := range raw {
			s, ok := v.(string)
			if !ok {
				return fmt.Errorf("spec.variables.%s: must be a string", k)
			}
			vars[k] = s
		}
	}
	var errs []error
	var walk func(node any, path string) any
	walk = func(node any, path string) any {
		switch v := node.(type) {
		case map[string]any:
			for _, k := range sortedKeys(v) {
				if path == "spec" && k == "variables" {
					continue
				}
				v[k] = walk(v[k], path+"."+k)
			}
			return v
		case []any:
			for i := range v {
				v[i] = walk(v[i], fmt.Sprintf("%s[%d]", path, i))
			}
			return v
		case string:
			out, unknown := expand(v, vars)
			for _, name := range unknown {
				errs = append(errs, fmt.Errorf("%s: ${%s} is not declared in spec.variables", path, name))
			}
			return out
		default:
			return v
		}
	}
	walk(spec, "spec")
	return errors.Join(errs...)
}

// resolveFiles reads every fromFile / fromDir relative to dir.
// files reads what a document names relative to its directory.
type files struct {
	read func(name string) ([]byte, error)
	glob func(pattern string) ([]string, error)
}

func osFiles(dir string) files {
	return files{
		read: func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(dir, name)) },
		glob: func(pattern string) ([]string, error) {
			found, err := filepath.Glob(filepath.Join(dir, pattern))
			for i := range found {
				found[i], _ = filepath.Rel(dir, found[i])
			}
			return found, err
		},
	}
}

// errNoFiles is what a document without a directory (a Kubernetes object) answers to fromFile and fromDir.
var errNoFiles = errors.New("a LogtoConfig object reads no file: inline it with `logtoctl render` first")

var noFiles = files{
	read: func(string) ([]byte, error) { return nil, errNoFiles },
	glob: func(string) ([]string, error) { return nil, errNoFiles },
}

// FromObject turns a LogtoConfig read from Kubernetes into a document, through the same steps as a file
// (interpolation, strict decoding, the JSON Schema), with no file to read: fromFile and fromDir are refused. It
// does not validate: call Validate.
func FromObject(obj *v1alpha1.LogtoConfig) (*v1alpha1.LogtoConfig, error) {
	raw, err := json.Marshal(struct {
		APIVersion string                   `json:"apiVersion"`
		Kind       string                   `json:"kind"`
		Metadata   map[string]string        `json:"metadata"`
		Spec       v1alpha1.LogtoConfigSpec `json:"spec"`
	}{v1alpha1.GroupVersion.String(), v1alpha1.Kind, map[string]string{"name": obj.Name}, obj.Spec})
	if err != nil {
		return nil, err
	}
	cfg, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	if err := resolveFiles(cfg, noFiles); err != nil {
		return nil, err
	}
	cfg.ObjectMeta = *obj.ObjectMeta.DeepCopy()
	return cfg, nil
}

func resolveFiles(cfg *v1alpha1.LogtoConfig, dir files) error {
	var errs []error
	text := func(path string, ts *v1alpha1.TextSource) {
		if ts == nil {
			return
		}
		if err := resolveText(ts, dir, cfg.Spec.Variables); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
		}
	}
	s := &cfg.Spec
	if sie := s.SignInExperience; sie != nil {
		text("spec.signInExperience.customCss", sie.CustomCSS)
		if b := sie.Branding; b != nil {
			text("spec.signInExperience.branding.logoUrl", b.LogoURL)
			text("spec.signInExperience.branding.darkLogoUrl", b.DarkLogoURL)
			text("spec.signInExperience.branding.favicon", b.Favicon)
			text("spec.signInExperience.branding.darkFavicon", b.DarkFavicon)
		}
	}
	if j := s.JWTCustomizer; j != nil {
		if j.AccessToken != nil {
			text("spec.jwtCustomizer.accessToken.script", &j.AccessToken.Script)
		}
		if j.ClientCredentials != nil {
			text("spec.jwtCustomizer.clientCredentials.script", &j.ClientCredentials.Script)
		}
	}
	for _, key := range sortedKeys(s.Connectors) {
		c := s.Connectors[key]
		if c.SMTP == nil {
			continue
		}
		path := "spec.connectors." + key + ".smtp.templates"
		if err := resolveTemplates(&c.SMTP.Templates, dir); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
		}
		for i := range c.SMTP.Templates.Items {
			text(fmt.Sprintf("%s.items[%d].content", path, i), &c.SMTP.Templates.Items[i].Content)
		}
		s.Connectors[key] = c
	}
	if e := s.EmailTemplates; e != nil {
		items, err := readTemplates[v1alpha1.LocalizedEmailTemplate](e.FromDir, dir, func(t *v1alpha1.LocalizedEmailTemplate) *v1alpha1.TextSource { return &t.Content })
		if err != nil {
			errs = append(errs, fmt.Errorf("spec.emailTemplates: %w", err))
		}
		e.Items, e.FromDir = append(e.Items, items...), ""
		for i := range e.Items {
			text(fmt.Sprintf("spec.emailTemplates.items[%d].content", i), &e.Items[i].Content)
		}
	}
	for _, tag := range sortedKeys(s.CustomPhrases) {
		p := s.CustomPhrases[tag]
		if err := resolvePhrases(&p, dir); err != nil {
			errs = append(errs, fmt.Errorf("spec.customPhrases.%s: %w", tag, err))
		}
		s.CustomPhrases[tag] = p
	}
	return errors.Join(errs...)
}

func resolvePhrases(p *v1alpha1.Phrases, dir files) error {
	if p.FromFile == "" {
		return nil
	}
	if p.Value != nil {
		return errors.New("value and fromFile are exclusive")
	}
	b, err := dir.read(p.FromFile)
	if err != nil {
		return fmt.Errorf("fromFile: %w", err)
	}
	var tree map[string]any
	if err := json.Unmarshal(b, &tree); err != nil {
		return fmt.Errorf("fromFile %s: not a JSON object: %w", p.FromFile, err)
	}
	raw, err := json.Marshal(tree)
	if err != nil {
		return err
	}
	p.Value, p.FromFile = &v1alpha1.Free{Raw: raw}, ""
	return nil
}

// expand replaces every ${name} of a text; it returns the names vars does not hold.
func expand(text string, vars map[string]string) (string, []string) {
	var unknown []string
	out := varPattern.ReplaceAllStringFunc(text, func(m string) string {
		if m == "$${" {
			return "${"
		}
		name := m[2 : len(m)-1]
		val, ok := vars[name]
		if !ok {
			unknown = append(unknown, name)
			return m
		}
		return val
	})
	return out, unknown
}

func resolveText(ts *v1alpha1.TextSource, dir files, vars map[string]string) error {
	if ts.FromFile == "" {
		if ts.As == "dataUri" || ts.As == "interpolated" {
			return fmt.Errorf("as: %s needs fromFile", ts.As)
		}
		return nil
	}
	if ts.Value != "" {
		return errors.New("value and fromFile are exclusive")
	}
	b, err := dir.read(ts.FromFile)
	if err != nil {
		return fmt.Errorf("fromFile: %w", err)
	}
	switch ts.As {
	case "dataUri":
		mt := mime.TypeByExtension(filepath.Ext(ts.FromFile))
		if mt == "" {
			return fmt.Errorf("fromFile %s: unknown media type for a data URI", ts.FromFile)
		}
		mt, _, _ = strings.Cut(mt, ";")
		ts.Value = "data:" + mt + ";base64," + base64.StdEncoding.EncodeToString(b)
	case "interpolated":
		text, unknown := expand(string(b), vars)
		if len(unknown) > 0 {
			return fmt.Errorf("fromFile %s: ${%s} is not declared in spec.variables", ts.FromFile, unknown[0])
		}
		ts.Value = text
	default:
		ts.Value = string(b)
	}
	ts.FromFile, ts.As = "", ""
	return nil
}

// resolveTemplates appends the templates of fromDir to the items.
func resolveTemplates(t *v1alpha1.EmailTemplates, dir files) error {
	items, err := readTemplates[v1alpha1.EmailTemplate](t.FromDir, dir, func(t *v1alpha1.EmailTemplate) *v1alpha1.TextSource { return &t.Content })
	if err != nil {
		return err
	}
	t.Items, t.FromDir = append(t.Items, items...), ""
	return nil
}

// readTemplates reads <dir>/<fromDir>/*.json, one template per file, sorted by file name; a template's
// content.fromFile is relative to its own file.
func readTemplates[T any](fromDir string, dir files, content func(*T) *v1alpha1.TextSource) ([]T, error) {
	if fromDir == "" {
		return nil, nil
	}
	found, err := dir.glob(filepath.Join(fromDir, "*.json"))
	if err != nil {
		return nil, fmt.Errorf("fromDir: %w", err)
	}
	if len(found) == 0 {
		return nil, fmt.Errorf("fromDir %s: no *.json template", fromDir)
	}
	sort.Strings(found)
	var items []T
	for _, f := range found {
		b, err := dir.read(f)
		if err != nil {
			return nil, err
		}
		var item T
		dec := json.NewDecoder(strings.NewReader(string(b)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&item); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(f), err)
		}
		if c := content(&item); c.FromFile != "" {
			c.FromFile = filepath.Join(filepath.Dir(f), c.FromFile)
		}
		items = append(items, item)
	}
	return items, nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

var docSchema = sync.OnceValues(func() (*openapi3.Schema, error) {
	var raw map[string]any
	if err := json.Unmarshal(v1alpha1.JSONSchema, &raw); err != nil {
		return nil, err
	}
	delete(raw, "$schema")
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var s openapi3.Schema
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return &s, nil
})

// schemaRules checks the document against the generated JSON Schema; each violation carries its path.
func schemaRules(root map[string]any) []error {
	s, err := docSchema()
	if err != nil {
		return []error{fmt.Errorf("the document schema: %w", err)}
	}
	var errs []error
	for _, p := range openapi.Validate(s, root) {
		errs = append(errs, errors.New(p))
	}
	return errs
}
