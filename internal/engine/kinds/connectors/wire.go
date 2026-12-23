package connectors

// The kind's own wire types. The config is sent to the connector, which validates it whole; the password travels in
// the body only (the client never logs nor wraps a body) and is masked in every plan.

type wireConnector struct {
	ID          string         `json:"id"`
	ConnectorID string         `json:"connectorId"`
	Type        string         `json:"type"` // Email, Sms or Social
	Config      map[string]any `json:"config"`
}

type smtpAuth struct {
	User string `json:"user"`
	Pass string `json:"pass"`
}

type smtpTemplate struct {
	UsageType   string `json:"usageType"`
	ContentType string `json:"contentType"`
	Subject     string `json:"subject"`
	Content     string `json:"content"`
}

type smtpConfig struct {
	Host       string         `json:"host"`
	Port       int            `json:"port"`
	Secure     bool           `json:"secure"`
	IgnoreTLS  bool           `json:"ignoreTLS"`     // always sent: false must override Logto's true
	RequireTLS bool           `json:"requireTLS"`    // always sent, like ignoreTLS
	TLS        *smtpTLS       `json:"tls,omitempty"` // declared whole: replaces Logto's; when nil, removed (body)
	Auth       smtpAuth       `json:"auth"`
	FromEmail  string         `json:"fromEmail"`
	ReplyTo    string         `json:"replyTo,omitempty"` // when empty, removed from what Logto holds (body)
	Templates  []smtpTemplate `json:"templates"`
}

// smtpTLS are the TLS options passed to nodemailer; rejectUnauthorized is never sent (verification stays on).
type smtpTLS struct {
	CA         string `json:"ca,omitempty"`
	Servername string `json:"servername,omitempty"`
}

// httpEmailConfig is the config of the HTTP e-mail connector; an empty authorization is removed from what Logto holds
// (body).
type httpEmailConfig struct {
	Endpoint      string `json:"endpoint"`
	Authorization string `json:"authorization,omitempty"`
}

type createConnector struct {
	ID          string `json:"id,omitempty"`
	ConnectorID string `json:"connectorId"`
	Config      any    `json:"config"`
}

// googleConfig is the config of the Google connector. An empty scope is not sent: what Logto holds survives.
type googleConfig struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
	Scope        string `json:"scope,omitempty"`
}

// updateConnector carries the whole config: the declared one over what Logto holds (kindkit.Overlay).
type updateConnector struct {
	Config any `json:"config"`
}
