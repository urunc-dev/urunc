/* global document$:readonly */

// In the drawer a nested level names its parent level next to the back
// arrow, so a reader knows where the level sits.
document$.subscribe(() => {
  document.querySelectorAll(".md-nav--primary .md-nav[data-md-level]").forEach((nav) => {
    if (Number(nav.dataset.mdLevel) < 2) {
      return;
    }

    const parent = nav.parentElement.closest(".md-nav[data-md-level]");
    const title = parent && parent.querySelector(":scope > .md-nav__title");
    if (!title) {
      return;
    }

    const own = nav.querySelector(":scope > .md-nav__title");
    if (own) {
      own.dataset.parent = title.textContent.trim();
    }
  });
});
