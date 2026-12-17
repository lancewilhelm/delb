# Documentation screenshots

These screenshots show the isolated local demo at the application revisions recorded below and in [documentation status](../developing/documentation-status.md). Books, people, email addresses, and collection names are synthetic.

The browser viewport is 1280 by 800. The demo blocks outbound connections, so external fonts and fallback icon collections can be unavailable. The screenshots explain navigation and controls; they do not establish production typography or every theme's appearance.

Capture replacements from the [synthetic setup](../developing/README.md#run-the-synthetic-demo). Keep screenshots alongside their guides and update the evidence record when the workflow changes.

The desktop dashboard screenshots use headless Chrome and a synthetic library of 26 invented titles with generated covers. `dashboard.png` shows the Library view in light mode at 1280 by 900, captured on 2026-11-28 from production build `b2fd92c`. The Library fixture includes two invented series. `readme-hero.png` shows the Reading view in dark mode at 1280 by 850 with a device scale factor of 2, captured on 2026-11-28 from production build `7051939`. The Reading capture was cropped to 1280 by 790 before resizing to 1600 pixels wide.

`dashboard-mobile.png` shows an earlier dashboard from production build `579c23d`, captured on 2026-11-04 at 390 by 844. The five synthetic books use fallback covers.

The PDF screenshots were captured on 2026-12-15 from a production build of the redesigned PDF reader, with a synthetic account and a generated 8-page PDF that has an outline. `pdf-reader.png` uses a 1280 by 900 viewport and shows the contents panel beside page 5. `pdf-reader-mobile.png` uses a 390 by 844 viewport at device scale factor 1. Both use the default App theme and Scroll layout. The capture ran in headless Chrome with a temporary profile, and the running demo blocks outbound requests. These captures do not establish physical-device or other-browser behavior.

`reader.png` shows the EPUB reader in Pages layout with the default settings (App theme, Charis, Single columns), captured on 2026-12-15 at 1440 by 900 from the reader redesign's development build. The book is a synthetic EPUB with invented text that was generated for the capture.

`readme-bookshelf.png`, `readme-phone-reader.png`, and `readme-phone-dashboard.png` were captured on 2026-12-16 from a production build of `main` at `f7eb5eb`, in dark mode, with a synthetic library of 26 invented titles, generated covers, and generated spines. `readme-bookshelf.png` crops the single bookcase from the Bookshelf view at 1440 by 1500 with a device scale factor of 2. The phone captures use a 390 by 844 viewport at a device scale factor of 3: the dashboard's Library view, and the EPUB reader on the first page of chapter 1 of an invented book. Each image was resized to 1100 pixels tall. The capture ran in headless Chrome with a temporary profile, and the running demo blocks outbound requests.
