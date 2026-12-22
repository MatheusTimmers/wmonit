# Windows desktop UX and visual design for bode (Rust + GPUI, gpui-pre 0.3.14)

Method note: learn.microsoft.com, docs.rs, zed.dev and linear.app could NOT be fetched from this session (DNS blocked by the sandbox network allowlist). Facts about those sources come from web-search result snippets (URL cited). The strongest evidence below comes from reading the actual source of the crates already in bode's lockfile (`~/.cargo/registry/src/*/gpui-pre-*-0.3.14`, `tauri-winrt-notification-0.8.1`), cited as crates.io links plus the file path. bode's own code was checked at `/home/user/bode-app` (Cargo.toml, `src/ui/mod.rs`, `src/ui/view.rs`).

## 1. Windows shell integration: tray, toasts, taskbar, jump lists, hotkeys, single-instance, autostart, updates, installers, signing

### Takeaway
gpui-pre 0.3.14 already ships three things bode is not using: real Windows toast notifications with action buttons (`cx.show_system_notification`), jump lists (`cx.set_dock_menu` / `update_jump_list`), and AUMID setup (`set_app_identity`, which bode already calls). Tray icon, global hotkey, single-instance, autostart and taskbar overlay/progress need extra crates or a few Win32 calls; Velopack is the best fit for install + auto-update of an unpackaged Rust exe, and signing will not remove SmartScreen warnings immediately.

### Cited Findings

**Toast notifications (biggest quick win)**
- gpui-pre 0.3.14 exposes `App::show_system_notification(SystemNotification { tag, title, body, actions: Vec<SystemNotificationAction{id,label}> })`, `App::dismiss_system_notification(tag)` and a response callback that returns `SystemNotificationResponse { tag, action_id: Option<..> }` (`None` = body clicked). Posting with the same tag replaces the previous toast. — [gpui-pre 0.3.14, src/platform.rs L715-747 and src/app.rs L2063-2090](https://crates.io/crates/gpui-pre/0.3.14)
- The Windows backend builds a `ToastGeneric` XML toast via WinRT `ToastNotificationManager`, hashes the tag because Windows caps toast tags at 64 chars, and wires `toast.Activated` to the response callback. — [gpui-pre-windows 0.3.14, src/system_notifications.rs](https://crates.io/crates/gpui-pre-windows/0.3.14)
- For unpackaged apps it requires `App::set_app_identity` first (otherwise logs "cannot show a system notification without an app identity" and shows nothing), then writes `HKCU\Software\Classes\AppUserModelId\{id}` with only `DisplayName` and calls `CreateToastNotifierWithId(id)`. `set_app_identity` also calls `SetCurrentProcessExplicitAppUserModelID`. — [gpui-pre-windows 0.3.14, src/system_notifications.rs L129-156, L190-198; src/platform.rs L898-913](https://crates.io/crates/gpui-pre-windows/0.3.14)
- bode already calls `cx.set_app_identity("dev.bode.app", "bode")` (`src/ui/mod.rs:30`) but only uses `window.request_attention()` (`src/ui/view.rs:1656`); grep found no use of `show_system_notification`. — local repo `/home/user/bode-app`
- Microsoft: unpackaged apps lack package identity; the preferred COM-activator route supports actions and in-process activation, while the "no COM / stub CLSID" route sacrifices features such as text input on toasts and in-process activation. — [Microsoft Learn: Send a local toast from other unpackaged apps](https://learn.microsoft.com/en-us/windows/apps/design/shell/tiles-and-notifications/send-local-toast-other-apps) (snippet only)
- Alternative crate: `tauri-winrt-notification` 0.8.1 (already in bode's registry as a transitive dep) has `Toast::new(app_id)`, `.title/.text1/.text2`, `.icon(path, IconCrop, alt)`, `.hero`, `.image`, `.sound`, `.add_button(content, action)`, `.progress(&Progress)` + `set_progress` (updatable progress bar toast), `.scenario`, `.on_activated`, `.on_dismissed`. — [tauri-winrt-notification 0.8.1 src/lib.rs](https://crates.io/crates/tauri-winrt-notification/0.8.1). Its README warns that using PowerShell's app id makes the toast claim to come from PowerShell. — [docs.rs README](https://docs.rs/crate/tauri-winrt-notification/0.7.2/source/README.md) (snippet)

**Jump lists (already in GPUI)**
- `App::set_dock_menu(Vec<MenuItem>)` on Windows becomes jump-list "Tasks": each item is an `IShellLinkW` to the current exe with argument `--dock-action {idx}`; the running instance receives `WM_GPUI_DOCK_MENU_ACTION` and dispatches the action. `App::update_jump_list(menus, entries)` adds a "recent folders" category (icon borrowed from explorer.exe, VS Code style) and returns entries the user removed. `App::add_recent_document(path)` also exists. — [gpui-pre-windows 0.3.14 src/destination_list.rs L64-175; src/platform.rs L323-345, L1244, L1375](https://crates.io/crates/gpui-pre-windows/0.3.14); [gpui-pre src/app.rs L3020-3039](https://crates.io/crates/gpui-pre/0.3.14)

**Taskbar attention / overlay / progress**
- `Window::request_attention()` on Windows is `FlashWindowEx` (what bode uses today). — [gpui-pre-windows src/window.rs L871-887](https://crates.io/crates/gpui-pre-windows/0.3.14)
- No `ITaskbarList3`/`SetOverlayIcon`/`SetProgressValue` usage exists anywhere in gpui-pre-windows 0.3.14 (grep returned nothing). — [gpui-pre-windows 0.3.14 source](https://crates.io/crates/gpui-pre-windows/0.3.14)

**Tray icon and global hotkey**
- `tray-icon` (tauri-apps): on Windows "an event loop must be running on the thread"; recommended to use `TrayIconEvent::set_event_handler` / `MenuEvent::set_event_handler` and forward events to your loop with a proxy so it wakes. — [docs.rs tray-icon](https://docs.rs/tray-icon) (snippet)
- `global-hotkey`: on Windows a win32 event loop must run on the thread that creates `GlobalHotKeyManager` (need not be main thread); the channel receiver gets nothing if `set_event_handler(Some(..))` was set. — [docs.rs global-hotkey](https://docs.rs/global-hotkey) (snippet)
- gpui-pre-windows creates its own message-only/hidden windows and pumps a Win32 message loop on the main thread (it handles custom `WM_GPUI_*` messages in platform.rs). — [gpui-pre-windows src/platform.rs L1244](https://crates.io/crates/gpui-pre-windows/0.3.14)

**Single instance / autostart**
- `auto-launch` 0.6 writes Run-key entries (HKLM first, falls back to HKCU when not admin) plus the `StartupApproved` key that Task Manager's Startup tab toggles; `auto-launcher` fork can detect when the user disabled it in Task Manager/Settings. HKLM requires admin; HKCU does not. — [auto-launch windows.rs](https://docs.rs/crate/auto-launch/0.6.0/source/src/windows.rs); [auto-launcher README](https://docs.rs/crate/auto-launcher/latest/source/README.md); [users.rust-lang.org thread](https://users.rust-lang.org/t/how-to-make-my-exe-autorun-in-windows/49045) (snippets)
- No source found in this session for a Rust single-instance crate; see Gaps.

**Install + auto-update: Velopack**
- Velopack's Rust crate: `VelopackApp::build().run()` must be first in `main()` (may terminate/restart the process for install/update hooks); updates from `HttpSource`, GitHub releases, local folder; delta packages; packaging with `vpk pack`, which needs the .NET 8 SDK on the build machine. — [docs.rs velopack](https://docs.rs/crate/velopack/latest) (snippet)
- Installs to `%LocalAppData%\{packId}` by default (`Setup.exe --installto` overrides); `vpk pack --msi` also emits an MSI; `--shortcuts Desktop,StartMenuRoot` controls shortcuts, which are created/removed automatically on install/uninstall. — [Velopack Windows docs](https://docs.velopack.io/packaging/operating-systems/windows); [shortcuts](https://docs.velopack.io/integrating/shortcuts); [installer](https://docs.velopack.io/packaging/installer) (snippets)
- Anecdotal: updates apply and relaunch in ~2 s without UAC. — [velopack README on docs.rs](https://docs.rs/crate/velopack/1.1.1/source/README.md) (snippet, project's own claim)

**Code signing and SmartScreen**
- Microsoft: EV certificates no longer give instant SmartScreen reputation; reputation builds with download volume per file hash, and only carries across versions when signed by the same publisher identity. — [Microsoft Learn: SmartScreen reputation](https://learn.microsoft.com/windows/apps/package-and-deploy/smartscreen-reputation) (snippet)
- Azure Artifact Signing (ex-Trusted Signing) went GA; "does not provide instant SmartScreen trust", same model as OV; individual developers limited to USA and Canada. — [Microsoft Learn: code signing options](https://learn.microsoft.com/en-us/windows/apps/package-and-deploy/code-signing-options); [Tech Community GA post](https://techcommunity.microsoft.com/blog/microsoft-security-blog/simplifying-code-signing-for-windows-apps-artifact-signing-ga/4482789) (snippets)
- Windows 11 Smart App Control blocks unsigned files without positive reputation. — [code signing options](https://learn.microsoft.com/en-us/windows/apps/package-and-deploy/code-signing-options) (snippet)
- 2026 Q&A threads report SmartScreen warnings returning after Microsoft's issuing CA changed around April 2026; Microsoft moderator said they are "actively looking into this"; no confirmed fix found. — [Q&A thread](https://learn.microsoft.com/en-us/answers/questions/5855708/trusted-signing-regression-in-smartscreen-reputati) (snippet)

### Inferences
- **Do first (almost free):** replace/augment `request_attention` with `cx.show_system_notification` for "Claude is waiting for you / task finished / usage limit reset", with actions like `Abrir` / `Adiar 15 min`, tagged per session so updates replace rather than stack. Pitfalls: (a) GPUI only registers `DisplayName`, so the toast may show a generic icon; adding `IconUri` (and optionally `IconBackgroundColor`) under the same HKCU key yourself is a likely fix (Microsoft's documented registry values for unpackaged AUMIDs; not verified in this session). (b) There is no COM activator, so clicking a toast after bode has exited will not relaunch/route into bode; only clicks while the process is alive arrive via `Activated`. (c) Focus Assist / Do Not Disturb suppresses toasts, so keep FlashWindowEx as a fallback.
- **Jump list:** `cx.set_dock_menu` with items "Nova tarefa", "Claude solto", "Terminal solto", "Verificar (bode check)"; `update_jump_list` with recent worktrees. Pitfall: items relaunch the exe with `--dock-action N`; without single-instance handling a second bode-app would start if bode is not running, so single-instance is a prerequisite.
- **Single instance:** `CreateMutexW(Global-less name like "Local\\dev.bode.app")` + `ERROR_ALREADY_EXISTS` check, then forward argv to the first instance (named pipe, or `FindWindowW` + `WM_COPYDATA`) and bring it to front (`AllowSetForegroundWindow` from the second process before exit, since Windows foreground-lock rules otherwise just flash the taskbar). Needs `windows-sys` features `Win32_System_Threading`, `Win32_Foundation`.
- **Taskbar overlay badge** (`ITaskbarList3::SetOverlayIcon`, needs HWND + an HICON, call after `TaskbarButtonCreated` registered message) is a good way to show "N Claudes waiting" with no tray; progress (`SetProgressState/SetProgressValue`) fits long ops (worktree creation, check). GPUI exposes the raw HWND via `raw-window-handle` on `Window` (assumed from GPUI's general API; verify). Pitfall: overlay is hidden when taskbar uses small buttons on older Windows; always pair with accessible description string.
- **Tray icon:** only if bode should keep running when the window closes. Because GPUI already runs a Win32 message loop on the main thread, creating `tray-icon` on the main thread inside GPUI startup should work, with events forwarded via `set_event_handler` into a GPUI channel (`async-channel` already a dep). Risk: tray-icon's menu uses `muda`, which needs its own message hooks; test carefully. Lower priority than toasts.
- **Global hotkey:** same threading rule; a "summon bode" hotkey (e.g. Ctrl+Alt+B) is cheap with `global-hotkey` or direct `RegisterHotKey(NULL, ...)` (WM_HOTKEY goes to the thread queue — GPUI's loop would need to surface it, which it does not; so the crate route with its own hidden window is simpler). Pitfall: hotkey collisions fail silently-ish; surface errors in settings.
- **Autostart:** use HKCU Run only (no admin), and respect `StartupApproved` so the toggle in bode mirrors Task Manager. If Velopack is adopted, point the Run entry at Velopack's stable stub path, not the versioned `current\` exe.
- **Installer choice for bode:** Velopack > Inno Setup > WiX/MSI > MSIX for this case: per-user, no UAC, delta auto-update, Rust SDK, still produces zip-like portable as well. MSIX would give package identity (free toasts with activation, clean uninstall) but requires signing every build and sandbox-y file-system virtualization that may break a terminal/worktree manager. Pitfall: Velopack restarts the process during hooks, so `VelopackApp::build().run()` must run before GPUI init in `src/app.rs`, and the console `bode.exe` must be packaged alongside so it updates too. Also note `vpk` needs .NET 8 in CI (GitHub Actions windows runners have it).
- **Signing:** without signing, each new version starts with zero SmartScreen reputation; signing with a stable identity (OV or Artifact Signing if eligible) lets reputation accumulate across versions. For a tool used by a small team, a realistic plan is: sign if possible, document "Mais informações > Executar assim mesmo", and keep the hash/zip stable.

### Gaps
- Could not read Microsoft Learn pages directly (blocked); registry values `IconUri`/`IconBackgroundColor` and COM activator details are from training knowledge, not verified this session.
- No verified source for a maintained Rust single-instance crate (e.g. `single-instance`, `tauri-plugin-single-instance` internals); recommended named-mutex approach is standard Win32 practice but unsourced here.
- Did not verify whether `tray-icon`/`muda` coexist cleanly with GPUI's Windows message loop; no GPUI app found doing it.
- Did not find Velopack docs on run-at-login or Rust-specific packaging guide.

## 2. Window chrome: Mica/Acrylic, snap layouts with custom title bar, DPI, remembering position, multi-monitor

### Takeaway
GPUI already implements snap layouts correctly for custom title bars (returns `HTMAXBUTTON` for `WindowControlArea::Max`, which bode uses), handles `WM_DPICHANGED`, and offers Mica/Mica Alt; what bode lacks is persisting window bounds/display and making Mica actually visible (requires non-opaque backgrounds and Windows 11 22H2+).

### Cited Findings
- `WindowBackgroundAppearance` = `Opaque` (default) | `Transparent` | `Blurred` | `MicaBackdrop` | `MicaAltBackdrop`; settable at creation (`WindowOptions.window_background`) or later with `Window::set_background_appearance`. — [gpui-pre 0.3.14 src/platform.rs L2989-3009; src/window.rs L3462](https://crates.io/crates/gpui-pre/0.3.14)
- Windows impl maps Mica → `DWMSBT_MAINWINDOW` (2) and Mica Alt → `DWMSBT_TABBEDWINDOW` (4) via `DwmSetWindowAttribute(DWMWA_SYSTEMBACKDROP_TYPE)`, and silently does nothing on builds < 22621 (Windows 11 22H2). `Blurred` uses the undocumented `SetWindowCompositionAttribute` accent. — [gpui-pre-windows 0.3.14 src/window.rs L925-945, L1605-1625](https://crates.io/crates/gpui-pre-windows/0.3.14); added in Zed PR #41842 ("Use DWM API for backdrop effects and add Mica/Mica Alt support") — [commit mirror](https://git.secluded.site/zed/commit/917148c5ce6b4801dee7ab191b6fb5144f84d0ea)
- Microsoft: Snap Layouts on a custom title bar appear only if `WM_NCHITTEST` returns `HTMAXBUTTON` over the max button; otherwise the button also loses hover/click behaviour. — [Microsoft Learn: apply snap layout menu](https://learn.microsoft.com/en-us/windows/apps/desktop/modernize/ui/apply-snap-layout-menu); [Q&A](https://learn.microsoft.com/en-us/answers/questions/571064/customized-title-bar-is-not-supporting-window-11-s) (snippets)
- GPUI does this: `WindowControlArea::Max if self.is_resizable => HTMAXBUTTON` (falls back to `HTCAPTION`/`HTNOWHERE`), and tracks NC button presses. — [gpui-pre-windows src/events.rs L990-992, L1102, L1152](https://crates.io/crates/gpui-pre-windows/0.3.14). bode's title bar uses `.window_control_area(WindowControlArea::Min/Max/Close/Drag)` (`src/ui/view.rs:1499-1574`) — local repo.
- Frameless Tauri apps cannot fix this from the frontend and need native hit-testing (e.g. a plugin injecting a transparent child window). — [DEV: Windows 11 snap layouts in a frameless Tauri app](https://dev.to/zbrooklyn/windows-11-snap-layouts-in-a-frameless-tauri-app-the-part-every-guide-gets-wrong-2fjh) (snippet)
- GPUI handles `WM_DPICHANGED` in the window proc. — [gpui-pre-windows src/events.rs L105](https://crates.io/crates/gpui-pre-windows/0.3.14)
- Window APIs available: `Window::window_bounds() -> WindowBounds` (Windowed/Maximized/Fullscreen with restore bounds), `Window::display(cx)`, `App::displays()`, `App::primary_display()`, `WindowOptions { window_bounds, display_id, window_background, app_id, is_resizable, ... }`, `Window::show_window_menu(pos)` (system menu on right-click), `Window::on_window_should_close`. — [gpui-pre src/window.rs L2885, L3390, L3479, L7410; src/platform.rs L2691-2759; src/app.rs L1705-1710](https://crates.io/crates/gpui-pre/0.3.14)
- bode opens with a fixed `WindowBounds::Windowed(bounds)` (`src/ui/mod.rs:35`), i.e. no persisted geometry. — local repo

### Inferences
- **Remember window geometry:** on `on_window_should_close` (and debounced on resize/move), store `window_bounds()` (keep the Maximized variant + its restore rect) and the display's UUID/id in bode's SQLite (rusqlite already a dep); on start, validate the rect intersects a current display (`cx.displays()`), else center on primary. Pitfall: store in logical pixels and clamp; monitors get unplugged.
- **Mica:** with Catppuccin Mocha's opaque `base` (#1e1e2e) everywhere, Mica will be invisible. To use it, make the title bar + sidebar background transparent (or `base` with ~0.75 alpha) and keep content panes opaque for terminal legibility. Fallback: on Windows 10 / 21H2 nothing happens, so the theme must still look right with opaque colours. Optional setting "Fundo: sólido / Mica"; low value relative to effort for a dev tool, but nice polish.
- **Title bar polish:** right-click on the drag area → `window.show_window_menu(position)` (native system menu: Restore/Move/Size/Minimize/Maximize/Close, Alt+Space parity). Double-click to maximize is handled by HTCAPTION. Caption buttons should be 46×32 px with Segoe Fluent Icons glyphs (E921 min, E922 max, E923 restore, E8BB close) — bode already uses E921/E8BB; close hover should be #C42B1C with white glyph (Windows 11 convention, from training knowledge).
- Snap layouts: already OK as long as the max button's element keeps `window_control_area(Max)` and is not covered by another hitbox; worth a manual test on Win11 (hover max button 0.5 s → layout flyout; Win+Z).

### Gaps
- Could not confirm how GPUI sets per-monitor DPI awareness (no `SetProcessDpiAwarenessContext` call found; likely via the app manifest). bode embeds a resource with `embed-resource`; verify its manifest declares `PerMonitorV2` + `longPathAware`.
- No source on Acrylic (DWMSBT_TRANSIENTWINDOW = 3) support in GPUI; not exposed in the enum.

## 3. GPUI capabilities and ecosystem (gpui-component, command palette, settings UI, theming, animations, accessibility)

### Takeaway
GPUI 0.3.x now has AccessKit-based accessibility, reduced-motion-aware animations and OS notifications; `gpui-component` (longbridge) offers 60-75+ components including a ready Settings page component (since v0.5.0), virtualized lists/tables, dock layout and themes, but it targets upstream `gpui`, so using it with `gpui-pre` needs a version check. Zed's rebuilt Settings Editor (categories left, controls right, file-backed, advanced stays JSON) is the reference model.

### Cited Findings
- gpui-pre 0.3.14 ships an accessibility guide: integrates **AccessKit**; nodes are exposed only if the element has an `.id(...)` and a non-`None` `.role(Role::...)`; global IDs must be unique per frame and stable across frames. — [gpui-pre 0.3.14 src/_accessibility.rs](https://crates.io/crates/gpui-pre/0.3.14); Windows backend depends on `accesskit_windows` (UI Automation → Narrator/NVDA/JAWS). — [gpui-pre-windows 0.3.14 Cargo.toml L50-54](https://crates.io/crates/gpui-pre-windows/0.3.14)
- Fork docs (rgpui/open-gpui) state the tree is built only when a screen reader connects, and AT actions arrive via `.on_a11y_action()`. — [rgpui accessibility docs](https://docs.rs/crate/rgpui/0.2.2/source/src/_accessibility.rs) (snippet; fork, treat as indicative)
- Animations respect `App::reduce_motion()` (springs and timed animations jump to end state), with a test `test_spring_animation_respects_reduced_motion`. — [gpui-pre src/elements/animation.rs L78, L285, L391, L896](https://crates.io/crates/gpui-pre/0.3.14)
- `Window::appearance()` / `observe_window_appearance` report OS Light/Dark. — [gpui-pre src/window.rs L2680, L3315](https://crates.io/crates/gpui-pre/0.3.14)
- gpui-component README: 75+ components and primitives, AccessKit roles/names/states/actions built into the interaction layer, semantic themes with multiple sizes and macOS/Windows-inspired look, `gpui-base` unstyled primitives, virtual lists with variable item heights, virtual-scrolling data tables, dock layout (resizable panels, draggable tabs, nested splits, serializable layout), code editor with Tree-sitter + LSP, Markdown/HTML rendering, charts, UI integration testing; used by Longbridge Pro. — [gpui-component README](https://raw.githubusercontent.com/longbridge/gpui-component/main/README.md)
- gpui-component Settings component (since v0.5.0): `Settings` → `SettingPage` → `SettingGroup` (GroupBox style) → `SettingItem` (title, optional description, `SettingField`), with built-in search filtering. — [gpui-component docs: settings](https://longbridge.github.io/gpui-component/docs/components/settings) (snippet)
- Zed "How We Rebuilt Settings in Zed": new Settings Editor with categories on the left and controls on the right, settings organised around the files they live in, and UI automation built into GPUI to test it. — [zed.dev blog](https://zed.dev/blog/settings-ui) (snippet). Zed docs: `ctrl-,` opens the Settings Editor; most settings editable there, advanced settings still in the JSON file; keymap editor (`ctrl-k ctrl-s`) writes back to keymap.json. — [Zed getting started](https://zed.dev/docs/getting-started.html); [Zed key bindings](https://zed.dev/docs/key-bindings) (snippets)

### Inferences
- **Settings UI for bode:** mirror Zed: `Ctrl+,` opens a "Configurações" view; left list of categories (Geral, GitLab, Jira, Claude, Terminal, Aparência, Atalhos, Avançado), right side with controls; every control writes back to the TOML (keep file as source of truth; use `toml_edit` to preserve comments/ordering rather than re-serialising with `toml`); "Abrir arquivo" button for advanced keys; search box filtering by title/description; secrets (tokens) as masked fields with "Testar conexão" button (a `bode check` sub-step). Live-reload on file change so hand edits still work.
- **gpui-component adoption:** attractive (Settings, Table, VirtualList, Notification-like popovers, Tooltip, Kbd), but it depends on the upstream `gpui` crate from Zed's git, while bode pins `gpui-pre =0.3.14`; mixing would mean two GPUI copies. Practical path: copy patterns (or vendored components) rather than depend, unless a gpui-component release that targets `gpui-pre` exists (not verified).
- **Command palette:** Zed's model (fuzzy match over all registered actions, shows key binding on the right, recent-first) is easy to replicate since GPUI actions are already registered (`KeyBinding` used in bode). A palette doubles as discoverability for shortcuts and replaces the need for a big help screen.
- **Accessibility work for bode:** add `.id()` + `.role()` (Button, Tab, ListItem, Row, StatusBar) + labels to the icon-only caption buttons, task rows and tab bar; this is now cheap because the plumbing exists in gpui-pre 0.3.14. Test with Narrator (Win+Ctrl+Enter) and Accessibility Insights for Windows.

### Gaps
- Could not verify whether gpui-component has a release compatible with `gpui-pre 0.3.14`.
- No authoritative statement found on Zed's overall screen-reader status in 2026 (search returned nothing specific).
- Did not inspect Zed's `picker`/`command_palette` crates directly (zed.dev/GitHub tree not fetched); description is from general knowledge.
- Loungy and other GPUI apps not researched (budget).

## 4. Visual design for a dense developer dashboard in a dark theme (hierarchy, status colour, empty states, onboarding, settings, micro-interactions)

### Takeaway
Best-in-class dark dev tools (Linear, Zed, VS Code) derive the whole theme from a few perceptual-colour inputs (LCH/OKLCH), keep chrome low-contrast and content high-contrast, never encode status with colour alone, and make keyboard-first navigation discoverable; bode's Catppuccin Mocha palette is a good base but should be generated into semantic tokens.

### Cited Findings
- Linear rebuilt theme generation in **LCH** instead of HSL so colours with equal lightness look equally light; themes are generated from 3 inputs (base, accent, contrast) instead of 98 hand-set variables; the contrast input enables very high-contrast themes for accessibility; the same generator now produces the main light and dark themes. — [Linear: How we redesigned the Linear UI](https://linear.app/blog/how-we-redesigned-the-linear-ui) (snippet)
- No official Linear source for status colour values was found (only third-party re-creations). — search result note, [Linear: behind the latest design refresh](https://linear.app/now/behind-the-latest-design-refresh)
- GPUI exposes OS appearance (light/dark) to follow system theme. — [gpui-pre src/window.rs L3315](https://crates.io/crates/gpui-pre/0.3.14)

### Inferences (design guidance, from established practice; not sourced in this session unless cited above)
- **Semantic tokens over raw palette:** define `surface.0/1/2` (Mocha crust/mantle/base/surface0), `text.primary/secondary/muted` (text/subtext1/overlay1), `border.subtle/strong`, `accent`, and `status.{waiting, running, done, error, idle}`. Generating tokens from a base + accent + contrast (Linear's approach) gives a light theme (Catppuccin Latte) and a high-contrast variant almost for free.
- **Hierarchy in dense lists:** one primary line per task (title in text.primary, 13-14 px Inter Medium), one meta line (branch, MR, Jira key in JetBrains Mono 12 px, text.muted); right-aligned status pill + relative time; tabular numbers (`font-feature tnum`) for counters/timers; 4 px grid, 28-32 px row height for dense mode.
- **Status colour:** always pair colour with shape/icon + text: e.g. "aguardando você" = amber filled dot + bell icon + label; running = blue spinner (static ring when reduce_motion); done = green check; error = red triangle; sleeping = grey moon. Keep status hues at similar perceived lightness (Catppuccin yellow/green/blue/red/peach already roughly balanced). Check text contrast >= 4.5:1 for body text and >= 3:1 for icons/UI parts (WCAG 2.x thresholds).
- **"Needs attention" surfacing (bode's core job):** a single persistent attention counter in the title bar (and in the taskbar overlay/toast), sorted "aguardando você" first; avoid red for "waiting" (it is not an error).
- **Empty states:** every list/view gets a one-line explanation + primary action + the shortcut (e.g. "Nenhuma tarefa. Ctrl+N cria uma a partir de uma issue do Jira"). Distinguish "empty" vs "loading" (skeleton rows) vs "failed" (error + Retry + `bode check` hint).
- **First run / onboarding:** detect missing config → checklist view (GitLab token, Jira URL/token, herdr-core reachable, Claude CLI found, worktree root) each with a Testar button, green checks as they pass; write the TOML for the user. This replaces "edit a TOML by hand" as the first experience.
- **Micro-interactions:** 120-180 ms ease-out for hover/press/expand, no motion for status changes except a brief highlight flash on the changed row; respect `cx.reduce_motion()`; toasts in-app (bottom-right, auto-dismiss 4-6 s, with Undo for destructive actions like archive).
- **Keyboard-first:** command palette (Ctrl+Shift+P / Ctrl+K), visible shortcut hints in tooltips and menus (Kbd chips), `?` for cheat sheet.

### Gaps
- Fluent 2 and Primer pages not fetched (blocked/budget); specific Fluent tokens (corner radius 4/8 px, caption sizes) are from training knowledge.
- No measured contrast ratios for Catppuccin Mocha pairs computed in this session.

## 5. Accessibility basics: focus visibility, screen reader support in GPUI, contrast

### Takeaway
GPUI (gpui-pre 0.3.14) now has real UI Automation support through AccessKit, but nothing is exposed unless elements get an id and a role; focus visibility and contrast are entirely the app's responsibility.

### Cited Findings
- AccessKit integration; only elements with an ID and a role are exposed; IDs must be stable across frames to be "the same" node. — [gpui-pre 0.3.14 src/_accessibility.rs](https://crates.io/crates/gpui-pre/0.3.14)
- AccessKit maps to Windows UI Automation (Narrator and third-party readers). — [rgpui accessibility docs](https://docs.rs/crate/rgpui/0.2.2/source/src/_accessibility.rs) (snippet, fork); [AccessKit repo](https://github.com/AccessKit/accesskit)
- The GPUI guide itself lists contrast, ability to disable animations, and text size scaling as accessibility concerns outside programmatic a11y. — [gpui-pre src/_accessibility.rs header](https://crates.io/crates/gpui-pre/0.3.14)
- Reduced motion is honoured by GPUI animations via `cx.reduce_motion()`. — [gpui-pre src/elements/animation.rs](https://crates.io/crates/gpui-pre/0.3.14)
- gpui-component claims AccessKit roles/names/states/relationships/actions built into its components and tested. — [gpui-component README](https://raw.githubusercontent.com/longbridge/gpui-component/main/README.md)

### Inferences
- Add a visible focus ring (2 px accent outline, offset 1-2 px) on every focusable element using `track_focus` + `focus_visible`-style styling; never rely on hover-only affordances (e.g. task row actions that appear only on hover need keyboard equivalents).
- Provide UI scale setting (font size 12-16) since GPUI does not follow the Windows "Text size" setting automatically (not verified).
- Detect Windows High Contrast (`SystemParametersInfo(SPI_GETHIGHCONTRAST)`) and switch to a high-contrast token set; GPUI has no built-in support (grep found nothing for high contrast).
- Label icon-only buttons (caption buttons, toolbar icons) via a11y label + tooltip.

### Gaps
- Exact GPUI method names for a11y labels/values and focus-visible styling were not enumerated (grep for `pub fn role|aria|tab_index` in div.rs returned nothing at the paths searched; they may live in a trait file). Verify in `gpui-pre-0.3.14/src/elements/div.rs` / `interactive.rs` before implementing.
- Did not test Narrator against bode.
