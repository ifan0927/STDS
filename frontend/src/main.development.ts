// Only the offline screenshot harness mounts this standalone component.
if (location.origin === 'https://stds.test' && location.pathname === '/rent-comparison-shot') {
  void import('./testing/rent-comparison.shot');
} else {
  void import('./main');
}
