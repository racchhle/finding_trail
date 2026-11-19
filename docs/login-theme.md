# FindingTrail login theme

The local Keycloak service mounts `infra/keycloak/themes/findingtrail` read-only. The theme extends the bundled `keycloak` theme, preserving native forms, field errors, password visibility, and authentication behavior. Only styles, login labels, and a footer are customized. No external fonts, scripts, or dependencies are added.

After pulling this change, run `docker compose up -d keycloak`. New installations select the theme through the realm import. Existing realms are not overwritten by startup import: in the Keycloak admin console select **findingtrail > Realm settings > Themes > Login theme > findingtrail**, then Save. Never delete the database volume to activate a theme.

Open http://localhost:5173 and choose the sign-in button. The credential page should show the FindingTrail mark, cream background, green button, and Indonesian labels. Check invalid credentials, keyboard focus, password visibility, and a narrow viewport. The master admin realm retains its original theme.

After editing assets, restart Keycloak to clear template caching. For local iteration only, Keycloak supports `--spi-theme--static-max-age=-1 --spi-theme--cache-themes=false --spi-theme--cache-templates=false`. Keep caching enabled in production. When upgrading Keycloak, check inherited markup and CSS selectors again.

Reference: https://www.keycloak.org/ui-customization/themes

## Verification (2026-11-12)

- Activated on the existing local `findingtrail` realm through the admin API; startup import also selects the theme for fresh installations.
- Existing real-Keycloak smoke passed with two temporary accounts: Authorization Code + PKCE, API identity, refresh, logout, mandatory PKCE and access guards. Test accounts were cleaned up.
- HTTP checks passed for branded HTML, Indonesian field/button labels, custom footer, stylesheet HTTP 200 and the invalid-credentials message. Responsive CSS is present.
- Visual screenshots, mobile layout, keyboard navigation and password-visibility interaction remain unverified: the browser automation host was unavailable. No frontend or backend source was changed by this theme work.
