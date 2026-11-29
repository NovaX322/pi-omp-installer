// Bundled extension. It reads only the current session's context counters.
export default function (pi) {
  function update(_event, ctx) {
    if (!ctx.hasUI) return;
    const usage = ctx.getContextUsage();
    const percent = usage?.percent;
    ctx.ui.setStatus('installer-context-meter', typeof percent === 'number'
      ? `Context remaining: ${Math.max(0, Math.round(100 - percent))}%`
      : 'Context remaining: unavailable');
  }
  pi.on('session_start', update);
  pi.on('turn_end', update);
  pi.on('model_select', update);
  pi.on('session_compact', update);
}
