// Moves the port of an address along with its encryption on the connection setup page.
"use strict";
// A port left at the default of an encryption follows the one chosen; a port somebody typed stays.
(function () {
  document.querySelectorAll('select[name^="addr_form_"]').forEach(function (select) {
    var purpose = select.name.slice("addr_form_".length);
    var port = document.getElementById("addr-port-" + purpose);
    var shown = document.getElementsByName("addr_shown_" + purpose)[0];
    var former = select.selectedOptions[0];
    select.addEventListener("change", function () {
      var chosen = select.selectedOptions[0];
      if (port && (port.value.trim() === "" || port.value === former.dataset.port)) {
        port.value = chosen.dataset.port;
      }
      if (shown) {
        shown.value = chosen.value;
      }
      former = chosen;
    });
  });
})();
