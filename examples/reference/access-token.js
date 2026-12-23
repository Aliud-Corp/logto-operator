const getCustomJwtClaims = async ({ context }) => ({
  roles: (context.user?.roles ?? []).map(({ name }) => name),
});
