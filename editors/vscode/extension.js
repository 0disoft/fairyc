const vscode = require('vscode');
require('./minimatch-validation').prepareLanguageClientPatterns();
const { LanguageClient } = require('vscode-languageclient/node');
let client;
async function activate(context) {
  if (!vscode.workspace.isTrusted) {
    context.subscriptions.push(vscode.workspace.onDidGrantWorkspaceTrust(() => start(context)));
    return;
  }
  await start(context);
}
async function start(context) {
  if (client) return;
  const command = vscode.workspace.getConfiguration('fairyc').get('server.path', 'fairyc-lsp');
  const watcher = vscode.workspace.createFileSystemWatcher('**/{*.fy,fairy.toml,fairy.lock}');
  context.subscriptions.push(watcher);
  client = new LanguageClient('fairyc', 'Fairy C', { command, args: [] }, {
    documentSelector: [{ scheme: 'file', language: 'fairyc' }],
    initializationOptions: { fairycSdkSourceNavigation: true },
    synchronize: { fileEvents: watcher }
  });
  try {
    await client.start();
    if (client.initializeResult?.capabilities.experimental?.fairycSdkSourceNavigation) {
      const sdkClient = client;
      context.subscriptions.push(vscode.workspace.registerTextDocumentContentProvider('fairyc-sdk', {
        provideTextDocumentContent(uri, token) {
          return sdkClient.sendRequest('fairyc/sdkSource', { uri: uri.toString() }, token);
        }
      }));
    }
  }
  catch (error) { client = undefined; vscode.window.showErrorMessage('Fairy C language server could not start. Check fairyc.server.path.'); }
}
async function deactivate() { if (client) { await client.stop(); client = undefined; } }
module.exports = { activate, deactivate };
