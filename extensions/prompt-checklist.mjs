// Bundled extension. This command displays a checklist without sending a prompt.
export default function (pi) {
  pi.registerCommand('prompt-checklist', {
    description: 'Show a checklist for writing a technical prompt',
    handler: async (_args, ctx) => {
      ctx.ui.notify('State the goal and relevant files. List constraints and expected output. Specify how to verify the result.', 'info');
    },
  });
}
