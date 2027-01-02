# Settings, appearance, and synchronization

Delb keeps account and global settings in the database and persists supported client state in localStorage. An inline SPA boot script applies persisted theme and font preferences before first paint. Client persistence improves continuity between visits; server rows remain the account-level source of truth.

## Settings ownership

| State                      | Owner and persistence                                                     |
| -------------------------- | ------------------------------------------------------------------------- |
| User settings              | Account JSON in `user_settings`; client store persists locally            |
| Global settings            | Installation JSON in `global_settings`; writes require system admin/owner |
| Provider secrets           | Server-side `global_secrets`; clients receive capability flags            |
| UI state and Books filters | Pinia stores with their own persistence choices                           |

The [user settings store](../../../app/stores/userSettings.ts) includes a desktop profile and optional mobile overrides. `activeSettings` selects the effective profile. [Device detection](../../../app/composables/useIsMobileDevice.ts) determines whether the mobile profile applies.

## Kindle

`kindleEmail` is an optional account setting shared across desktop and mobile profiles and the [Kindle view](kindle.md#kindle-view). Readers set or clear it under **Settings → Connections → Kindle**. Delb stores it in the existing account settings document. The sender comes from [Kindle delivery settings](kindle.md) or the host’s SMTP environment variables.

The same page shows the sender address that the reader approves in Amazon, from `GET /api/kindle`. Readers don't configure a sender. An admin configures the shared SMTP relay or Gmail OAuth connection under **Settings → Admin → Kindle**. See [SMTP delivery](kindle.md#smtp-delivery) and [Gmail delivery](kindle.md#gmail-delivery).

## Tablet display

`tabletDisplay` is an optional account setting with two values, `shareReading` and `allowRemoteUpdates`, both `false` by default. It is one choice per account, so the store keeps the mobile profile's copy equal to the account's copy. `shareReading` shows the reader's books, progress, ratings, and queue to other accounts on the tablet display. `allowRemoteUpdates` also lets those accounts change them, and has no effect without `shareReading`. Only the reader can change these values, under **Settings → General → Tablet display** (through `PUT /api/settings/user`). See [Tablet Display access](library-access.md#tablet-display) and the [tablet display reference](tablet-display.md#opt-in-settings).

## Settings in the search window

The [search window](global-search.md) offers the Appearance settings through the same user settings store and active device profile. [searchCommands.ts](../../../app/utils/searchCommands.ts) lists them. Theme selection uses `useThemeAppearance`; custom theme colors and book field order use the same components as Appearance settings. A new Appearance setting needs an entry there.

Each group on the Appearance page has an anchor, such as `/settings/appearance#dashboard`, which the window links to.

## Navigation layout

`navigation.layout` is `top` or `sidebar` and defaults to `top`. `navigation.sidebarCollapsed` defaults to `false`. Both belong to the active desktop or mobile profile. **Layout** in **Appearance → Navigation** and the search window's **Sidebar navigation** switch set the layout; the collapse button at the top of the sidebar sets `sidebarCollapsed`. Unknown layouts fall back to `top`, and anything other than `true` leaves the sidebar expanded.

[AppHeader](../../../app/components/AppHeader.vue) decides which layout renders, so only pages that include it get navigation; the readers, sign-in pages, and temporary links have neither. With `sidebar`, it teleports [AppSidebar](../../../app/components/AppSidebar.vue) into `#app-sidebar` in [app.vue](../../../app/app.vue), beside the routed page. [AppViewBar](../../../app/components/AppViewBar.vue) and [ViewSelectorDropdown](../../../app/components/ViewSelectorDropdown.vue) render nothing in that layout, so pages keep only their own tool rows. Both navigations take their items from [navItems](../../../app/utils/navItems.ts); only the sidebar lists Home.

Below 768 CSS pixels the sidebar becomes a drawer, and `sidebarCollapsed` does not apply. AppHeader shows a slim bar with a menu button and the current view's name. The drawer closes when a link is chosen, the route changes, the scrim is selected, or **Escape** is pressed, and focus returns to the menu button.

## Extra top padding

**Appearance → Mobile → Extra top padding** (0 to 48 px, default 0) moves the top of the installed app down, out of the band that iOS blurs in Home Screen web apps ([WebKit bug 301994](https://bugs.webkit.org/show_bug.cgi?id=301994)). The band depends on the phone, so [useAppTopPadding](../../../app/composables/useAppTopPadding.ts) keeps the value in `localStorage` under `delb.appTopPadding`. It is not part of the account settings, and signing out does not clear it.

[Shared CSS](../../../app/assets/css/main.css) defines `--top-inset` as the top safe area, plus this padding when `display-mode` is `standalone`. The top bar, sidebar, full-screen search window, and readers use it. Use `--top-inset` instead of `env(safe-area-inset-top)` for anything else at the top edge of the screen.

AppHeader also keeps a fixed, opaque element behind the bar. WebKit takes the status bar color from it.

## Client boot and sign-in

1. The inline [SPA boot script](../../../app/utils/spaBootScript.ts) reads `delb.userSettings` from `localStorage` and sets the first-paint background, favicon, and font in `<head>`. The favicon is the Delb mark in the resolved theme's main color, built from the same [template](../../../app/utils/favicon.ts) that the app uses after it mounts. The font is the saved font on every route, or Nunito when nothing is saved, which matches what the app applies. It applies custom theme CSS immediately. For a preset it keeps the app content hidden until the theme stylesheet loads or fails, while the page paints the selected background.
2. The [client auth plugin](../../../app/main.ts) fetches the active session via `GET /api/auth/get-session` before route middleware executes.
3. The [sync plugin](../../../app/plugins/init-sync.ts) pulls account and global settings via `GET /api/settings` when signed in, including after login and registration. [One request](../../../app/utils/pullSettings.ts) fills both stores.

This keeps initial paint fast without server-side rendering while still reconciling persisted local preferences with database-backed account settings on load.

## App fonts

The `fontFamily` setting belongs to the active desktop or mobile profile and defaults to Nunito. The [font list](../../../app/utils/fontFamilies.ts) supplies the Appearance picker, search window, and boot script.

`bookTitleFont` belongs to the active desktop or mobile profile. It applies to the details heading and its inline title field. It accepts PT Serif and Noto Serif, and defaults to the interface font.

Delb bundles the official WOFF2 files for [Allo 1.1.1](https://github.com/joshpuckett/allo/tree/b37d6d19b638fae82d8bc000571882af2fbf0d62), the Latin, Greek, and Cyrillic build of [Katagami Text 1.6](https://katagami.kevinliu.studio/), and [Paper Mono](https://github.com/paper-design/paper-mono/tree/74fc5537cc1f7b39aa8cccfa7dd3822e17143cca). The book description editor also uses Paper Mono for HTML source. The [font license notices](../../../public/licenses/fonts/) ship with the app.

## Fixed and system appearance

The current account field is `themePreference`, defined in [themePreference.ts](../../../app/utils/themePreference.ts):

```json
{
  "mode": "system",
  "fixed": "guage_light",
  "light": "guage_light",
  "dark": "guage_dark"
}
```

Fixed mode uses `fixed`. System mode chooses `light` or `dark` from the operating-system preference. The defaults use system mode with the Guage light/dark pair. A legacy `theme` value migrates to a fixed preference when the store normalizes it.

The [SPA boot script](../../../app/utils/spaBootScript.ts) injects the initial fixed, system, or custom theme resource synchronously before first paint. The [client plugin](../../../app/plugins/init-theme.ts) watches the OS preference, resolved theme, preview, and custom palette. `useThemeAppearance` reads the OS preference when the module loads, so the first render resolves the same theme as the boot script.

[useThemeAppearance](../../../app/composables/useThemeAppearance.ts) selects a fixed theme, assigns a light/dark slot, or returns to system mode. Theme previews do not become saved selections until a selection action updates the settings.

Custom colors live in `customTheme`. A theme slot or fixed choice can select `custom`; the palette then supplies CSS roles through [custom theme utilities](../../../app/utils/customTheme.ts). `theme: 'custom'` is the legacy shape, not the current settings contract.

## Interface contrast

**Settings → Appearance → Themes → Contrast** adjusts interface text and structural borders from 50–200%, in 5-point steps. The default and reset value is 100%, which preserves the original theme. Backgrounds, accent fills, book covers, and EPUB content retain their colors.

The control follows T3 Code's piecewise function. Below 100%, text blends toward the theme background in OKLab, while borders fade toward transparency. Above 100%, text blends toward black on light backgrounds or white on dark backgrounds. Borders blend toward the original foreground at one-quarter strength: 150% adds a 12.5% border boost, and 200% adds 25%.

Labels over accent and error fills use the fill's background and contrast target. Status messages retain their authored colors at 100% and follow the same text curve. Focus and selection accents keep their theme colors.

`appearanceContrast` belongs to each user settings profile, including independent mobile settings. Changes apply immediately and use the existing debounced account sync. Missing or invalid values use 100%; finite values are rounded and clamped to the supported range.

The [contrast utility](../../../app/utils/appearanceContrast.ts) owns the coefficients and chooses the target from the palette background. The [contrast initializer](../../../app/plugins/init-contrast.ts) applies saved coefficients and updates target rules in the browser. Target rules follow fixed and system themes, custom palettes, and temporary previews without modifying the saved colors. [Shared CSS](../../../app/assets/css/main.css) derives separate text and border roles; browsers without OKLab color mixing retain the original theme.

## Write acknowledgements and concurrent changes

`PUT /api/settings/user` receives the settings document and its `updatedAt` revision. [The handler](../../../internal/settings/handlers.go) accepts a newer revision, or acknowledges an identical repeat of the stored revision/content. It returns the stored row and whether the write was accepted.

The client tracks acknowledged revisions. A rejected write rebases the pending local changes onto the returned server row and retries with a later revision. Stale pulls and delayed responses must not overwrite acknowledged or pending changes. User settings timestamps use millisecond storage; global settings use their separate server contract.

Synchronization is request-driven. The current implementation does not claim a live cross-device subscription. Other devices pull on the supported initialization/sign-in paths.

## Sign-out and permissions

The [auth composable](../../../app/composables/useAuth.ts) resets account/UI state and clears the known persisted account, UI, and filter keys when signing out. Server sessions and each endpoint's permission checks remain authoritative.

Tag visibility rules control cover and file visibility. Settings persistence does not grant access to another user's books or expose provider tokens.

See [book view design record](../../archive/book-view-settings.md), [system architecture](../architecture.md), and [the verification record](../documentation-status.md).

## Dashboard

`dashboard.view` is `library`, `reading`, or `year` and defaults to `library`. The **Library | Reading | Year** toggle at the top of the dashboard sets it, so the dashboard opens on the reader's last choice. Unknown values fall back to `library`. Older settings may still hold `dashboard.showStatusBar`; normalization drops it, because the dashboard no longer has a status bar.

`readingGoals` maps a four-digit year to the number of books the reader wants to finish in it, from 1 to 999. It is empty by default, sits outside the device profiles, and applies to both. **Set a goal** in the dashboard's [Year view](dashboard.md#year-view) writes it. Normalization drops other keys and values.

`dashboard.libraryArt` is `pile`, `wall`, or `shelf` and defaults to `pile`. **Library art** in **Appearance → Dashboard**, or the **⋯** menu in the dashboard's Library view, sets it. Unknown values fall back to `pile`.

`dashboard.shelfSpinesOnly` defaults to `false`. **Spine art only** in **Appearance → Dashboard**, shown while Library art is Shelf, limits the Library view's shelf to books with spine artwork. Non-boolean values fall back to `false`.

`dashboard.pileSize` is `auto` or a whole number from 1 to 250, and defaults to `auto`. **Pile size** in **Appearance → Dashboard** sets it: **Auto**, or **Custom** with the **Books per pile** slider. It sets how many books every pile holds, in the Library view and on Pile tiles; `auto` keeps 24 in the Library view (20 on narrow screens) and 10 on a tile. Numbers are rounded and clamped; other values fall back to `auto`.

`dashboard.pilePourMode` is `staggered`, `together`, or `none` and defaults to `none`. **Pile pour** in **Appearance → Dashboard** sets it for the Library view and Pile tiles. The system's reduced-motion preference skips the drop in every mode.

`dashboard.pourSpeed` is a whole number from 1 to 10 and defaults to 5. **Pour speed** in **Appearance → Dashboard** sets it while **Staggered** is selected. Delb saves the speed when another mode is selected. The default pours a pile in at most 2.5 seconds; each level scales that time by 5 ÷ level, so 10 takes half as long and 1 five times as long. Other values are rounded and clamped; non-numbers fall back to 5.

`dashboard.wallMotion` is `off` or `up` and defaults to `off`. **Wall motion** in **Appearance → Dashboard** and the search window's **Wall drift** switch set it; the Library view's **⋯** menu does not. With `up`, the Library view's wall drifts slowly upward unless the system asks for reduced motion. Unknown values fall back to `off`, which leaves room for more directions later.

`dashboard.wallDriftSpeed` is a whole number from 1 to 10 and defaults to 3. Each level adds 3 CSS pixels per second, so the default drifts at 9. **Drift speed** in **Appearance → Dashboard** (shown while Wall motion is Drift up) and the search window's **Wall drift speed** slider set it. Other values are rounded and clamped; non-numbers fall back to 3.

`dashboard.cardArt.default` is `auto` or one of `collage`, `fan`, `stack`, `shelf`, `pile`, or `wall`, and defaults to `auto`. **Default card art** in **Appearance → Dashboard** sets it. `dashboard.cardArt.overrides` maps a tile key (`reading`, `to_be_read`, `finished`, `dnf`, `none`, or `shelf:<id>`) to that tile's style; each tile's **⋯** menu writes it. Choosing **Use default** writes `null`, which normalization removes, and **Reset … to the default** clears every override. Unknown styles are dropped. Both settings use the active desktop or mobile profile. See the [dashboard reference](dashboard.md) for what each style draws.

## Share cards

`shareCard.promptOnFinish` defaults to `true`. While it is on, choosing **Finished** for one book shows a toast that offers a share card. **Don't ask again** in the toast sets it to `false`, and **Offer a share card when I finish a book** in **Settings → General → Share cards** turns it back on. Any value other than `false` normalizes to `true`. It uses the active desktop or mobile profile. The **Share → Reading status card** action on a book page does not depend on it. See the [share cards reference](share-cards.md).

## Cover reading-status badges

`coverStyle.showReadingStatus` defaults to `false`. **Reading status badges** in **Appearance → Cover Style** updates this setting through the existing settings sync and active desktop or mobile profile.

The badge appears in the top-right of grid, list, and dashboard shelf covers. It uses `--main-color` against `--bg-color`, stays outside cover grayscale effects, and is hidden during bulk selection mode. To be read uses a bookmark, Reading uses an open book, Finished uses a check, and DNF uses a circle-slash. An unset or unknown status has no badge.

## Cover gloss

`coverStyle.gloss` selects `off`, `classic` (the default), or `rounded` for covers rendered by `BookCover`, including dashboard art. The active desktop or mobile profile saves the choice. Profiles with the former `coverStyle.glossySpine` setting migrate `true` to Classic and `false` to Off.

## Spine gloss

`coverStyle.detailSpineGloss` defaults to `true`. **Spine gloss** in **Appearance → Cover Style** controls the shared gloss overlay on bookshelf spines and spine artwork on the book detail page. It uses the active desktop or mobile profile. `coverStyle.grayscale` applies to both covers and spines.

## Book detail spine display

`coverStyle.showDetailSpine` defaults to `true`. **Show spine on book details** in **Appearance → Cover Style** controls whether custom spine artwork is shown beside the cover on book detail pages. It uses the active desktop or mobile profile and does not affect bookshelf views or the book editor. When disabled, book detail pages render the standalone cover and skip requesting the spine image.

## Spine generation prompt

The administrator can edit the shared generation prompt in **Settings → Admin → Spine generation**. The saved template is stored in `system_state` and applies to subsequent generation requests. It is a single prompt sent to the image endpoint, not a separate system-role message. The template must include `{{title}}`, `{{authors}}`, `{{reference}}`, and `{{instructions}}`. The server substitutes the book metadata, reference-image instructions, and the editor's additional instructions when building each request.

The [prompt endpoint](../../../internal/settings/handlers.go) requires an administrator and checks the last saved value to reject conflicting edits. The default template and substitution rules live in [the Go spine service](../../../internal/spines/prompt.go). Restoring the default in the editor takes effect when the administrator saves it.

## Database backups

Admins and the Owner configure [database backups](../../hosting/backups.md) under **Settings → Admin → Backups**. The [backup package](../../../internal/backup/service.go) owns the schedule, snapshots, verification, and retention. Its settings live in the single-row `backup_settings` table rather than in `global_settings`, so that the server can validate them and a client that replaces the global settings document can't change them.

| Endpoint                               | Behavior                                                                                                                                                                         |
| -------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET /api/settings/admin/backups`      | Returns the settings, the resolved folder, whether that folder is inside the database folder, the next run, the latest result, the latest success, and the backups in the folder |
| `PUT /api/settings/admin/backups`      | Validates and saves the settings, then reschedules. Returns `400` with a message for an invalid value or folder                                                                  |
| `POST /api/settings/admin/backups/run` | Starts a backup in the background and returns `202` with the status. Returns `409` while another backup runs                                                                     |

Each endpoint requires an Admin or Owner session. `PUT` and `POST` also require a trusted `Origin` or `Referer`. All three return `503` for an in-memory database, except that `GET` reports `available: false` instead.

The settings fields are `enabled`, `frequency` (`daily`, `weekly`, or `interval`), `timeOfDay` (`HH:MM`), `weekday` (`0` for Sunday through `6`), `intervalHours` (1–8760), `timeZone` (an IANA name), `directory` (an absolute path, or empty for `backups/` next to the database), and `keep` (1–10000).

The scheduler computes the next run from the later of the last scheduled attempt and the time when the settings were saved. It wakes at least once an hour to recompute, and it takes one catch-up backup after a restart that missed a scheduled time. Delb writes a `backup_runs` row only after an attempt finishes, so a snapshot never contains a record of its own run. It keeps the newest `keep` × 2 rows, but at least 100 and at most 10,000, and always the last scheduled one. The status reports a backup in progress from server memory.
