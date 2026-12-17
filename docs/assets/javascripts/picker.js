// The picker on the home page shows which guests and monitors go together.
// A click on a guest marks the monitors that cannot boot the guest, and a
// click on a monitor marks the guests that the monitor cannot boot. The
// strip under the pills shows the annotations and a sample image of the
// pair. The listener sits on the document, because instant navigation
// replaces the page.
(() => {
  const fits = (guest, monitor) =>
    guest.dataset.monitors.split(" ").includes(monitor.dataset.monitor);

  function press(pills, pressed) {
    pills.forEach((pill) => {
      pill.setAttribute("aria-pressed", pill === pressed);
    });
  }

  // A pill that does not go with the last pick is dashed. The description
  // tells a screen reader the same.
  function markOff(pill, off) {
    pill.classList.toggle("pill--off", off);
    if (off) {
      pill.setAttribute("aria-description", "Does not go with the last pick");
    } else {
      pill.removeAttribute("aria-description");
    }
  }

  function show(picker, name, pill) {
    picker.querySelector(`[data-out="${name}"]`).textContent =
      pill.dataset[name];
    const link = picker.parentElement.querySelector(
      `[data-out="${name}-link"]`,
    );
    link.textContent = pill.textContent;
    link.href = pill.dataset.href;
  }

  // The sample image of the pair comes from the list of the guest, which
  // has one entry per monitor.
  function showImage(picker, guest, monitor) {
    const link = picker.querySelector('[data-out="image"]');
    const entry = guest.dataset.images
      .split(" ")
      .map((item) => item.split("="))
      .find((item) => item[0] === monitor.dataset.monitor);
    link.closest("div").hidden = !entry;
    if (entry) {
      link.textContent = entry[1];
      link.href = guest.dataset.samples;
    }
  }

  // A pill that moved by itself rings once. A reflow between the removal
  // and the addition of the class restarts the ring.
  function ring(pill) {
    pill.classList.remove("pill--moved");
    void pill.offsetWidth;
    pill.classList.add("pill--moved");
  }

  document.addEventListener("animationend", (event) => {
    if (event.animationName === "urunc-pill-moved") {
      event.target.classList.remove("pill--moved");
    }
  });

  document.addEventListener("click", (event) => {
    const pill = event.target.closest(".picker .pill");
    if (!pill) {
      return;
    }
    const picker = pill.closest(".picker");
    const guests = Array.from(picker.querySelectorAll("[data-guest]"));
    const monitors = Array.from(picker.querySelectorAll("[data-monitor]"));
    const pressed = (pills) =>
      pills.find((other) => other.getAttribute("aria-pressed") === "true");

    // The clicked pill stays. The pill of the other row moves to the first
    // one that fits, unless the current one fits already.
    let guest = pressed(guests);
    let monitor = pressed(monitors);
    const before = pill.dataset.guest ? monitor : guest;
    if (pill.dataset.guest) {
      guest = pill;
      if (!fits(guest, monitor)) {
        monitor = monitors.find((other) => fits(guest, other));
      }
    } else {
      monitor = pill;
      if (!fits(guest, monitor)) {
        guest = guests.find((other) => fits(other, monitor));
      }
    }

    press(guests, guest);
    press(monitors, monitor);
    const after = pill.dataset.guest ? monitor : guest;
    if (after !== before) {
      ring(after);
    }
    guests.forEach((other) => {
      markOff(other, !pill.dataset.guest && !fits(other, monitor));
    });
    monitors.forEach((other) => {
      markOff(other, Boolean(pill.dataset.guest) && !fits(guest, other));
    });
    show(picker, "guest", guest);
    show(picker, "monitor", monitor);
    showImage(picker, guest, monitor);
  });
})();
