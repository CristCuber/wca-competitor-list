// Bright/dark theme, shared by the local web page and the GitHub Pages site.
// Loaded in <head> without defer so the theme is set before the page is
// drawn and does not flash: the saved choice, or the system's setting.
(function () {
  var root = document.documentElement;
  var saved = localStorage.getItem("theme");
  root.dataset.theme = saved === "light" || saved === "dark" ? saved
    : matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";

  document.addEventListener("DOMContentLoaded", function () {
    var buttons = document.querySelectorAll("[data-set-theme]");
    function show() {
      buttons.forEach(function (b) {
        b.setAttribute("aria-pressed", String(b.dataset.setTheme === root.dataset.theme));
      });
    }
    buttons.forEach(function (b) {
      b.addEventListener("click", function () {
        root.dataset.theme = b.dataset.setTheme;
        localStorage.setItem("theme", b.dataset.setTheme);
        show();
      });
    });
    show();
  });
})();
