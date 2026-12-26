(function () {
  try {
    var raw = localStorage.getItem('budde:layout:v1');
    var parsed = raw ? JSON.parse(raw) : null;
    var scheme = (parsed && parsed.themeScheme) || 'system';
    var theme = (parsed && parsed.themeId) || 'daylight';
    if (scheme !== 'light' && scheme !== 'dark' && scheme !== 'system') scheme = 'system';
    if (typeof theme !== 'string' || !/^[a-z0-9_-]{1,32}$/i.test(theme)) theme = 'daylight';
    document.documentElement.dataset.scheme = scheme;
    document.documentElement.dataset.theme = theme;
    var meta = document.querySelector('meta[name="color-scheme"]');
    if (meta) meta.setAttribute('content', scheme === 'system' ? 'light dark' : scheme);
  } catch (_e) {}
})();
