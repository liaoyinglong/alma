// Standalone design fixture. No browser or extension APIs, external
// messages, network requests, input dispatch, or page/iframe access.
const modes = [...document.querySelectorAll('[name=feedback]')];
const description = document.getElementById('mode-description');
const replay = document.getElementById('replay');
const overlay = document.getElementById('presentation');
const ring = document.getElementById('ring');
const action = document.getElementById('action');
const stage = overlay.parentElement;
const target = document.getElementById('mock-target');
const descriptions = {
  off: 'No visual overlay.',
  minimal: 'Ghost pointer and click ring only.',
  full: 'Ghost pointer, click ring and a short action label.',
};
let mode = 'full';
let timer;
function clear() {
  clearTimeout(timer);
  overlay.hidden = ring.hidden = action.hidden = true;
}
function place() {
  // Measure only elements in this synthetic page. Start at the target's
  // own left quarter, away from its status label.
  const bounds = stage.getBoundingClientRect();
  const row = target.getBoundingClientRect();
  overlay.style.setProperty('--demo-x', `${row.left - bounds.left + row.width * .46}px`);
  overlay.style.setProperty('--demo-y', `${row.top - bounds.top + row.height * .48}px`);
}
function showClick() {
  if (mode === 'off') return;
  place();
  overlay.hidden = false;
  ring.hidden = false;
  action.textContent = 'Click';
  action.hidden = mode !== 'full';
  timer = setTimeout(clear, 1800);
}
function play() {
  clear();
  if (mode === 'off') return;
  overlay.style.setProperty('--demo-x', '36%');
  overlay.style.setProperty('--demo-y', '22%');
  overlay.hidden = false;
  action.textContent = 'Move pointer';
  action.hidden = mode !== 'full';
  timer = setTimeout(showClick, 420);
}
modes.forEach(input => {
  input.addEventListener('change', () => {
    if (!input.checked) return;
    mode = input.value;
    description.textContent = descriptions[mode];
    replay.disabled = mode === 'off';
    play();
  });
});
replay.addEventListener('click', play);
window.addEventListener('resize', clear);
