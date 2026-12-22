try {
  var t = localStorage.getItem('stellwerk.design');
  if (t === 'hell' || t === 'dunkel') document.documentElement.dataset.theme = t;
} catch (e) {}
