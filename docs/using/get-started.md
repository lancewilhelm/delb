# Create an account and find your library

You need a running Delb installation and its URL. For a local demonstration with synthetic books, follow the [contributor setup](../developing/README.md#run-the-synthetic-demo).

## Create an account

1. Open Delb. An installation with no users redirects you to **Register**.
2. Enter your name, email address, password, and matching password confirmation. Passwords must be at least eight characters long.
3. Select **Register**.

Delb signs you in and opens the dashboard. On a fresh installation, the first account that registers becomes the system Owner.

After the Owner exists, registration is closed until an administrator turns on **Allow Registration**. While it is on, each new self-registration creates a [Reader](library-access.md#server-roles) account, which can browse and read but not change the library.

If registration is closed, ask the installation administrator to [create your account](library-access.md#add-accounts). Delb does not send invitation email.

## Find your library

Select **Books** in the navigation to browse the library. Every account shares the same library. An administrator can hide some books from your account with [tag visibility rules](library-access.md#tag-visibility-rules), so you might not see every book on the server.

Ask an administrator for the Editor role if you need to add or edit books.

## Move the navigation to a sidebar

By default, the views sit in a row under the header. To list them down the left side instead, open **Settings → Appearance → Navigation** and choose **Sidebar** for **Layout**. You can also turn on **Sidebar navigation** in the [search window](find-books.md#search-and-run-commands).

The sidebar lists **Home** (the dashboard), **Books**, **Shelves**, **To be read**, and **Wishlist**, then the **Browse** views: Authors, Series, Publishers, Genres, and Tags. Search and Settings sit at the bottom, and Editors also get **Add book** above them. Select the collapse button at the top to show only icons; Delb remembers the choice. On a narrow screen, the sidebar opens from the menu button in the top left and closes when you choose a page or press **Escape**.

The reader and the sign-in pages don't show the sidebar. The choice follows your account. If you turn on **Separate mobile settings** under **Settings → Appearance → Device Settings**, phones keep their own choice.

## Use the dashboard

Select **Delb** in the header from any page to open the dashboard. It describes the books that you can see.

Press **Tab** to reach **Search and commands** and **Settings** in the header. Press **Enter** to open the focused control.

The **Library | Reading | Year** toggle at the top chooses which view leads. The views fade into each other in browsers that support the transition, and switch immediately with reduced motion enabled. Delb remembers your choice, so the dashboard opens the way you left it.

- **Library** shows how many books, authors, and series you can see, along with art made from your books. Select **Browse all books** to open every book with filters cleared. **Recently added** below shows the newest books.
- **Reading** shows the books you're reading, with authors, when you last recorded progress, and how far along you are. Select a book to open it. Books with an ebook file also have a **Read** button. The hero also counts the books and pages you finished this year and the size of your To be read queue. **Up next** below shows the top of your queue. Right-click or long-press a cover to change its reading status.
- **Year** shows the books you finished this year as a shelf, with your pages, your days in a row, and a calendar of the days you read. Select a spine to open its book. Use the year buttons to look back at earlier years. A goal is optional: select **Set a goal** and enter a number of books to see open places on the shelf. A book that you read twice counts twice.

Below that, **Your reading** has a card for Reading, To be read, and Finished. To be read opens your ranked queue; the others open the Books view filtered to that status. Find DNF and No status books with the Books view's status filter. **Your shelves** shows your first three shelves and a **New shelf** card; select **Show all … shelves** to see the rest.

The **⋯** menu in the Library view changes its art: Pile, Wall, or Shelf. Each card's **⋯** menu changes its card art: Collage, Fan, Stack, Shelf, Pile, or Wall. The Wall starts at a random cover from your recent books each time you open the dashboard. **Wall motion** in **Appearance → Dashboard** makes new covers drift in from below. Shelf stands the books' spines in a row. Turn on **Spine art only** to show only books that have spine art.

Use **Settings → Appearance → Dashboard → Reading backdrop** to adjust the art behind books in progress on wide screens. Set it to **0%** for a clear background.

To leave a book out of your dashboard, open its details and choose **Hide from dashboard** in the **Dashboard** row. Delb leaves the book out of artwork and lists for your account and still includes it in your totals. You can find it in **Books** or search and choose **Show on dashboard** to restore it.

A Pile shows a random handful of the list's books, and you can drag them around. On dashboard cards, fewer books land closer to the center and their covers stay the same size. In **Appearance → Dashboard**, **Pile size** sets how many books each pile holds, up to 250. **Pile pour** lets you drop books one by one (**Staggered**), drop them **All at once**, or start with the books in place (**No pour**, the default). **Pour speed** controls the staggered drop. When your system reduces motion, the books start in place in every mode.

See the [dashboard reference](../developing/reference/dashboard.md) for list order and data rules.

![Library view of the dashboard showing the book count, a pile of covers, and recently added books](../images/dashboard.png)

## Sign in again

Open `/login`, enter your email and password, and select **Login**. Delb restores your account settings after sign-in.

To change your password, open **Settings → General**. Delb then signs out your other browsers and devices. E-reader and agent connections keep working until you revoke them.

If a form reports an error, correct the named field and submit again. A failed registration does not establish that an account or usable session exists.

## Install Delb as an app

You can add Delb to your home screen or dock so that it opens in its own window with the Delb icon.

- **iPhone or iPad (Safari):** select **Share**, then **Add to Home Screen**.
- **Android (Chrome):** open the browser menu and select **Install app** or **Add to Home screen**.
- **Desktop (Chrome or Edge):** select the install icon in the address bar, or open the browser menu and select **Install Delb**.

Browsers offer installation only when Delb is served over HTTPS, or from `localhost`. The installed app is the same web app: it needs a connection to your Delb server and does not work offline.

Recent iOS versions can blur the top edge of installed web apps. If the top bar looks blurred on your iPhone or iPad, open **Settings → Appearance → Mobile** in the installed app and raise **Extra top padding** until the bar is sharp. The value is saved on that device only and has no effect in a browser tab.

To reach search with your thumb, turn on **Search button at the bottom right** in the same group. It moves the search button out of the header on phones.

## Change appearance from the search window

1. Press **Command+Shift+P** on a Mac or **Ctrl+Shift+P** on another computer. The search window opens with commands and settings only.
2. Search for a setting, such as **reading status badges**, **contrast**, or **system dark theme**.
3. Press **Enter** or select the result. A switch changes at once, a slider opens under its row, and a setting with several choices opens its list. In a theme list, each theme shows on the page as you move to it. Press **Enter** to keep it, or **Escape** to return to yours. In **Favorite themes**, press **Delete** to remove the highlighted one.

The window stays open, so you can see the change and try another. It also opens the custom theme editor and the order of the grid and list fields. Changes use the active device profile and save like changes in **Settings → Appearance**.

## Change the app font

Open **Settings → Appearance → Font** and select a font, such as **Allo**, **Katagami Text**, or **Paper Mono**. You can also search for any of these fonts by name in the search window. The interface updates immediately and your choice saves automatically.

Under **Book title font** in the same group, choose **PT Serif** or **Noto Serif** to set book titles on the details page in a serif. **Interface font** keeps titles in your app font. In the search window, search for **book title font**.

When editing a book description, select **HTML** to see the source in Paper Mono.

## Adjust interface contrast

1. Open **Settings → Appearance**.
2. Move **Contrast** below 100% to soften text and borders, or above 100% to strengthen them.
3. Select **Reset contrast to 100%** to restore the original theme.

To choose the themes that Delb uses for your system's light and dark modes, right-click or long-press a theme under **Themes**. On a keyboard, focus the theme and press **Shift+F10**.

Changes save automatically. When separate mobile settings are enabled, the slider changes the active device profile. See the [contrast reference](../developing/reference/settings.md#interface-contrast) for the text and border behavior.

Continue with [adding books](add-books.md). For the implementation behind registration and owner setup, read [account initialization](../developing/core-workflows.md#account-initialization).
