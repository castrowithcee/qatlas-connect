// Keeps the recovery key out of the copy of the page a browser holds for its back button.
"use strict";
(function () {
  window.addEventListener("pagehide", function () {
    var key = document.getElementById("recovery-key");
    if (key) {
      key.textContent = "";
    }
  });
  window.addEventListener("pageshow", function (event) {
    if (event.persisted) {
      window.location.reload();
    }
  });
})();
