const API_URL = 'https://185-182-108-216.sslip.io';
const TRANSACTIONS = 'Транзакции';
const REPORT = 'Отчёт';

function onOpen() {
  SpreadsheetApp.getUi().createMenu('Go Finance')
    .addItem('Подключиться', 'showSignIn')
    .addItem('Подготовить листы', 'prepareSheets')
    .addSeparator()
    .addItem('Сохранить выбранную транзакцию', 'saveSelectedTransaction')
    .addItem('Установить бюджет', 'setBudget')
    .addItem('Обновить отчёт', 'refreshReport')
    .addToUi();
}

function showSignIn() {
  const panel = HtmlService.createHtmlOutputFromFile('SignIn').setWidth(380).setHeight(285);
  SpreadsheetApp.getUi().showModalDialog(panel, 'Подключение к Go Finance');
}

function signIn(email, password, register) {
  const session = request_('/auth/' + (register ? 'register' : 'login'), 'post', {email, password}, false);
  PropertiesService.getUserProperties().setProperties({
    FINANCE_TOKEN: session.token,
    FINANCE_EXPIRY: session.expires_at
  });
  return 'Подключение установлено до ' + new Date(session.expires_at).toLocaleTimeString('ru-RU');
}

function prepareSheets() {
  const book = SpreadsheetApp.getActive();
  const tx = book.getSheetByName(TRANSACTIONS) || book.insertSheet(TRANSACTIONS);
  if (!tx.getLastRow()) {
    tx.getRange('A2').setValue('Транзакции');
    tx.getRange('A3').setValue('Заполните строку и выберите в меню Go Finance «Сохранить выбранную транзакцию».');
    tx.getRange('A4:F4').setValues([['Дата', 'Категория', 'Сумма, ₽', 'Описание', 'ID API', 'Статус']]);
    tx.getRange('A5:A').setNumberFormat('yyyy-mm-dd');
    tx.getRange('C5:C').setNumberFormat('#,##0.00');
    tx.setColumnWidth(4, 260);
    formatHeader_(tx, 'A4:F4', 4);
  }
  const report = book.getSheetByName(REPORT) || book.insertSheet(REPORT);
  if (!report.getLastRow()) {
    const zone = book.getSpreadsheetTimeZone();
    const today = Utilities.formatDate(new Date(), zone, 'yyyy-MM-dd');
    report.getRange('A2').setValue('Отчёт по расходам');
    report.getRange('A3').setValue('Задайте период включительно, затем выберите «Обновить отчёт».');
    report.getRange('A4:D4').setValues([['С', today.slice(0, 7) + '-01', 'По', today]]);
    report.getRange('A6').setValue('Итого, ₽');
    report.getRange('A8:D8').setValues([['Категория', 'Расходы, ₽', 'Бюджет, ₽', 'Использовано']]);
    report.getRange('B6').setNumberFormat('#,##0.00');
    report.getRange('B9:C').setNumberFormat('#,##0.00');
    report.getRange('D9:D').setNumberFormat('0.00%');
    formatHeader_(report, 'A8:D8', 8);
  }
}

function saveSelectedTransaction() {
  runWithFeedback_(() => {
    const book = SpreadsheetApp.getActive();
    const cell = book.getActiveRange();
    if (!cell || cell.getSheet().getName() !== TRANSACTIONS || cell.getRow() < 5 || cell.getNumRows() !== 1) {
      throw new Error('Выберите одну строку с данными на листе «Транзакции».');
    }
    const guard = LockService.getDocumentLock();
    if (!guard.tryLock(5000)) throw new Error('Таблица занята. Повторите операцию.');
    try {
      const row = cell.getSheet().getRange(cell.getRow(), 1, 1, 6);
      const [date, category, amount, description, id] = row.getValues()[0];
      if (id) throw new Error('У этой строки уже есть ID сохранённой транзакции.');
      if (!String(category).trim()) throw new Error('Укажите категорию.');
      const created = request_('/transactions', 'post', {
        date: date_(date), category: String(category).trim(), amount: amount_(amount),
        description: String(description)
      });
      cell.getSheet().getRange(cell.getRow(), 5, 1, 2).setValues([[created.id, 'Сохранено']]);
      book.toast('Транзакция сохранена');
    } finally {
      guard.releaseLock();
    }
  });
}

function setBudget() {
  runWithFeedback_(() => {
    const ui = SpreadsheetApp.getUi();
    const category = ui.prompt('Категория бюджета');
    if (category.getSelectedButton() !== ui.Button.OK) return;
    const limit = ui.prompt('Лимит в рублях');
    if (limit.getSelectedButton() !== ui.Button.OK) return;
    request_('/budgets', 'post', {category: category.getResponseText().trim(), limit: amount_(limit.getResponseText())});
    SpreadsheetApp.getActive().toast('Бюджет сохранён');
  });
}

function refreshReport() {
  runWithFeedback_(() => {
    const book = SpreadsheetApp.getActive();
    const page = book.getSheetByName(REPORT);
    if (!page) throw new Error('Сначала подготовьте листы.');
    const from = date_(page.getRange('B4').getValue());
    const to = date_(page.getRange('D4').getValue());
    const data = request_('/reports/summary?from=' + from + '&to=' + to, 'get');
    const rows = data.categories.map(row => [
      text_(row.category), row.spent, row.budget ?? '',
      row.budget_used_percent == null ? '' : row.budget_used_percent / 100
    ]);
    if (page.getLastRow() >= 9) page.getRange(9, 1, page.getLastRow() - 8, 4).clearContent();
    page.getRange('B6').setValue(data.total);
    if (rows.length) page.getRange(9, 1, rows.length, 4).setValues(rows);
    book.toast('Отчёт обновлён');
  });
}

function request_(path, method, data, authenticated = true) {
  const headers = {};
  if (authenticated) {
    const properties = PropertiesService.getUserProperties();
    const token = properties.getProperty('FINANCE_TOKEN');
    const expires = properties.getProperty('FINANCE_EXPIRY');
    if (!token || !expires || new Date(expires).getTime() <= Date.now()) {
      throw new Error('В меню Go Finance выберите «Подключиться» и войдите в аккаунт.');
    }
    headers.Authorization = 'Bearer ' + token;
  }
  const options = {method, headers, muteHttpExceptions: true, followRedirects: false};
  if (data !== undefined) {
    options.contentType = 'application/json';
    options.payload = JSON.stringify(data);
  }
  const response = UrlFetchApp.fetch(API_URL + '/api' + path, options);
  let body;
  try {
    body = JSON.parse(response.getContentText());
  } catch (_) {
    throw new Error('API вернул ответ в неожиданном формате (HTTP ' + response.getResponseCode() + ').');
  }
  if (response.getResponseCode() >= 300) {
    if (response.getResponseCode() === 401 && authenticated) {
      throw new Error('Сеанс истёк. Подключитесь снова через меню Go Finance.');
    }
    throw new Error(body.error || 'Запрос не выполнен.');
  }
  return body;
}

function amount_(raw) {
  const value = Number(String(raw).trim().replace(',', '.'));
  if (!Number.isFinite(value) || value <= 0 || Math.abs(value * 100 - Math.round(value * 100)) > 1e-5) {
    throw new Error('Укажите положительную сумму с точностью до двух знаков.');
  }
  return Number(value.toFixed(2));
}

function date_(value) {
  const timezone = SpreadsheetApp.getActive().getSpreadsheetTimeZone();
  const result = value instanceof Date ? Utilities.formatDate(value, timezone, 'yyyy-MM-dd') : String(value).trim();
  if (!/^\d{4}-\d{2}-\d{2}$/.test(result)) throw new Error('Укажите дату в формате ГГГГ-ММ-ДД.');
  return result;
}

function text_(value) {
  return /^\s*[=+\-@]/.test(value) ? "'" + value : value;
}

function formatHeader_(sheet, range, frozen) {
  sheet.setFrozenRows(frozen);
  sheet.getRange(range).setBackground('#17324d').setFontColor('#ffffff').setFontWeight('bold');
  sheet.getRange('A2').setFontSize(14).setFontWeight('bold');
}

function runWithFeedback_(work) {
  try {
    work();
  } catch (error) {
    SpreadsheetApp.getUi().alert(error.message || String(error));
  }
}
