// The menu under a tab opens on hover through the stylesheet. This script
// opens the menu for touch and for the keyboard, and closes the menu after
// a click. The listeners sit on the document, because instant navigation
// replaces the tabs on every page.
(() => {
  const ITEM = ".md-tabs__item--menu";
  let pointer = "mouse";
  let clicked = -1;

  const items = () => Array.from(document.querySelectorAll(ITEM));

  function setOpen(item, open) {
    if (open) {
      clicked = -1;
      delete document.documentElement.dataset.uruncMenu;
    }
    item.classList.toggle("urunc-menu-open", open);
    item.querySelector(".md-tabs__link").setAttribute("aria-expanded", open);
  }

  function closeAll(except) {
    items().forEach((item) => {
      if (item !== except) {
        setOpen(item, false);
      }
    });
  }

  document.addEventListener("pointerdown", (event) => {
    pointer = event.pointerType;
    if (!event.target.closest(ITEM)) {
      closeAll();
    }
  });

  document.addEventListener("click", (event) => {
    const item = event.target.closest(ITEM);
    if (!item) {
      return;
    }

    // The first tap on a tab opens its menu. The second tap follows the link.
    const tab = event.target.closest(".md-tabs__link");
    if (tab && pointer !== "mouse" && !item.classList.contains("urunc-menu-open")) {
      event.preventDefault();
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
  });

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
