// The menu under a tab opens on hover through the stylesheet. This script
// opens the menu for touch and for the keyboard, and closes the menu after
// a click and on Escape. The listeners sit on the document, because instant
// navigation replaces the tabs on every page.
(() => {
  const ITEM = ".md-tabs__item--menu";
  let pointer = "mouse";
  let clicked = -1;
  // The time when the pointer entered a tab, and whether a pen rested on
  // the tab before its press. The rest matches the hover delay of 0.2s.
  let entered = 0;
  let rested = false;

  const items = () => Array.from(document.querySelectorAll(ITEM));

  function setOpen(item, open) {
    if (open) {
      clicked = -1;
      delete document.documentElement.dataset.uruncMenu;
    }
    item.classList.toggle("urunc-menu-open", open);
  }

  function shown(item) {
    return getComputedStyle(item.querySelector(".urunc-menu")).visibility === "visible";
  }

  function closeAll(except) {
    items().forEach((item) => {
      if (item !== except) {
        setOpen(item, false);
      }
    });
  }

  document.addEventListener("pointerover", (event) => {
    const item = event.target.closest && event.target.closest(ITEM);
    if (item && !item.contains(event.relatedTarget)) {
      entered = event.timeStamp;
    }
  });

  document.addEventListener("pointerdown", (event) => {
    pointer = event.pointerType;
    rested = pointer === "pen" && event.timeStamp - entered >= 200;
    if (!event.target.closest(ITEM)) {
      closeAll();
    }
  });

  // The click listener runs in the capture phase. Instant navigation
  // listens on the body and ignores defaultPrevented, so the first tap
  // must stop the click before the body sees the click.
  document.addEventListener("click", (event) => {
    const item = event.target.closest(ITEM);
    if (!item) {
      return;
    }

    // The first tap on a tab opens its menu. The second tap follows the link.
    // A pen that hovers has opened the menu already, so its tap follows the
    // link at once. A screen that cannot hover opens no menu on hover, so
    // a mouse on such a screen opens the menu with a first click as well.
    // A click from the keyboard has no detail, and Enter follows the link.
    // A tap on a screen that hovers also sets the hover state, and without
    // the delay of the motion the hover rule shows the menu at once. So only
    // a pen that rested on the tab trusts the shown menu, and every other
    // tap checks the open class.
    const tab = event.target.closest(".md-tabs__link");
    const tapped = event.detail !== 0 &&
      (pointer !== "mouse" || !matchMedia("(hover: hover)").matches);
    const open = rested
      ? shown(item)
      : item.classList.contains("urunc-menu-open");
    if (tab && tapped && !open) {
      event.preventDefault();
      event.stopPropagation();
      closeAll(item);
      setOpen(item, true);
      return;
    }

    // The pointer is still over the tab after the new page shows up. The
    // menu stays closed until the pointer leaves the tab.
    if (event.target.closest("a")) {
      clicked = items().indexOf(item);
      document.documentElement.dataset.uruncMenu = "closed";
      closeAll();
    }
  }, true);

  document.addEventListener("mouseover", (event) => {
    if (clicked < 0) {
      return;
    }

    const item = event.target.closest(ITEM);
    if (!item || items().indexOf(item) !== clicked) {
      clicked = -1;
      delete document.documentElement.dataset.uruncMenu;
    }
  });

  document.addEventListener("keydown", (event) => {
    // A key press ends the touch input, so Enter on a tab follows the link
    pointer = "mouse";

    // Escape closes a menu that the pointer opened, while the pointer stays.
    // The menu opens again after the pointer leaves the tab.
    const hovered = document.querySelector(ITEM + ":hover");
    if (event.key === "Escape" && hovered) {
      clicked = items().indexOf(hovered);
      document.documentElement.dataset.uruncMenu = "closed";
    }

    const item = event.target.closest && event.target.closest(ITEM);
    if (!item) {
      return;
    }

    const tab = item.querySelector(".md-tabs__link");
    if (event.key === "ArrowDown" && event.target === tab) {
      event.preventDefault();
      closeAll(item);
      setOpen(item, true);
      item.querySelector(".urunc-menu a").focus();
    } else if (
      (event.key === "ArrowDown" || event.key === "ArrowUp") &&
      event.target.closest(".urunc-menu")
    ) {
      // The arrows move through the links in DOM order. ArrowDown on the
      // last link goes to the first. ArrowUp on the first goes to the tab.
      event.preventDefault();
      const links = Array.from(item.querySelectorAll(".urunc-menu a"));
      const index = links.indexOf(event.target.closest("a"));
      if (event.key === "ArrowDown") {
        links[(index + 1) % links.length].focus();
      } else if (index > 0) {
        links[index - 1].focus();
      } else {
        tab.focus();
      }
    } else if (event.key === "Escape") {
      setOpen(item, false);
      tab.focus();
    }
  });

  // The search result list is a Tab stop. But the search closes as soon as
  // the search box loses the focus, so a Tab lands on a hidden list. The
  // list leaves the Tab order. The arrow keys still reach the results.
  document.addEventListener("keydown", (event) => {
    const list = document.querySelector(".md-search__scrollwrap");
    if (event.key === "Tab" && list) {
      list.tabIndex = -1;
    }
  });

  // The menu closes when the focus leaves its tab
  document.addEventListener("focusout", (event) => {
    const item = event.target.closest && event.target.closest(ITEM);
    if (item && !item.contains(event.relatedTarget)) {
      setOpen(item, false);
    }
  });
})();
