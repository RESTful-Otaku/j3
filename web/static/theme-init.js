// Runs synchronously in <head> before first paint so a saved light theme does
// not flash the dark default. Kept as an external file because the app CSP
// forbids inline scripts.
try {
  var theme = localStorage.getItem('j3-theme');
  if (theme) document.documentElement.dataset.theme = theme;
} catch (error) {
  /* private mode / storage disabled: keep the default */
}
