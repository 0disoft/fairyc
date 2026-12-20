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
    context.subscriptions.push(vscode.commands.registerCommand('fairyc.contractCleanup', showContractCleanup));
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
async function showContractCleanup() {
  const editor = vscode.window.activeTextEditor;
  if (!editor || editor.document.languageId !== 'fairyc' || !vscode.workspace.isTrusted) return;
  if (!client?.initializeResult?.capabilities.experimental?.fairycContractCleanup) {
    return vscode.window.showWarningMessage('Use fairyc-lsp from Fairy C 2.99 or later.');
  }
  const {document, selection} = editor;
  const version = document.version;
  const selected = await vscode.window.showOpenDialog({
    canSelectMany: false, filters: {'Fairy C binding review': ['json']}, openLabel: 'Load contract review'
  });
  if (!selected?.length) return;
  try {
    const raw = await vscode.workspace.fs.readFile(selected[0]);
    if (raw.byteLength > 8 * 1024 * 1024) throw new Error('Review exceeds 8 MiB.');
    const report = JSON.parse(Buffer.from(raw).toString('utf8'));
    const changed = () => document.isClosed || document.version !== version ||
      vscode.workspace.textDocuments.some(d => d.isDirty && (d.uri.toString() === selected[0].toString() ||
        report.source?.navigation?.inputs?.some(i => d.uri.path.endsWith('/' + i.path))));
    if (changed()) throw new Error('Save changed inputs and regenerate the report.');
    const sites = await client.sendRequest('fairyc/contractCleanup', {
      textDocument: {uri: document.uri.toString(), version},
      position: {line: selection.active.line, character: selection.active.character}, report
    });
    if (changed()) throw new Error('The document changed during review. Retry with a current report.');
    if (!sites.length) return vscode.window.showInformationMessage('No mapped cleanup at this call.');
    const locations = sites.map(site => client.protocol2CodeConverter.asLocation(site));
    await vscode.commands.executeCommand('editor.action.showReferences', document.uri, selection.active, locations);
  } catch (error) {
    vscode.window.showWarningMessage('Fairy C contract review: ' + error.message);
  }
}

async function deactivate() { if (client) { await client.stop(); client = undefined; } }
module.exports = { activate, deactivate };
