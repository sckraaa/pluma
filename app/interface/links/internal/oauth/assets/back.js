// Goes back to the app by itself (task 166); the button is for a browser
// that opens an app only when the person asks.
(function () {
  var back = document.getElementById('music-back');
  if (back) window.location.replace(back.href);
})();
