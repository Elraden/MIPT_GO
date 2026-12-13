const TX = 'Траты'
const BUDGET = 'Бюджеты'
const REPORT = 'Отчёт'

function onOpen() {
  SpreadsheetApp.getUi().createMenu('CashCraft')
    .addItem('Настроить листы', 'setup')
    .addItem('Войти или зарегистрироваться', 'showLogin')
    .addItem('Обновить отчёт', 'refreshReport')
    .addItem('Выйти', 'logout')
    .addToUi()
}

function setup() {
  const book = SpreadsheetApp.getActive()
  for (const [name, columns] of [
    [TX, ['Дата', 'Категория', 'Сумма', 'Описание', 'Отправить', 'Статус']],
    [BUDGET, ['Категория', 'Лимит', 'Отправить', 'Статус']]
  ]) {
    if (book.getSheetByName(name)) continue
    const sheet = book.insertSheet(name)
    header_(sheet, 1, columns)
    sheet.setColumnWidths(1, columns.length, 140)
    sheet.setColumnWidth(columns.length, 320)
    sheet.getRange(2, columns.length - 1, sheet.getMaxRows() - 1).insertCheckboxes()
    sheet.getRange(name === TX ? 'C2:C' : 'B2:B').setNumberFormat('#,##0.00')
    if (name === TX) sheet.getRange('A2:A').setNumberFormat('yyyy-mm-dd')
  }
  if (!book.getSheetByName(REPORT)) {
    const sheet = book.insertSheet(REPORT)
    const now = new Date()
    sheet.setColumnWidths(1, 4, 170)
    sheet.getRange('A1:D1').setValues([['С', new Date(now.getFullYear(), now.getMonth(), 1), 'По', now]])
    sheet.getRangeList(['B1', 'D1']).setNumberFormat('yyyy-mm-dd').setBackground('#e4f6ed')
    sheet.getRange('A2').setValue('Всего расходов')
    sheet.getRange('A2:B2').setFontWeight('bold').setBackground('#ecf2fa')
    sheet.getRange('B2').setNumberFormat('#,##0.00')
    header_(sheet, 4, ['Категория', 'Расходы', 'Лимит', 'Использовано'])
    sheet.getRange('B5:C').setNumberFormat('#,##0.00')
    sheet.getRange('D5:D').setNumberFormat('0.00%')
  }
  const exists = ScriptApp.getProjectTriggers().some(t => t.getHandlerFunction() === 'sendRow')
  if (!exists) ScriptApp.newTrigger('sendRow').forSpreadsheet(book).onEdit().create()
  onOpen()
  book.toast('Листы готовы. Войдите через меню CashCraft.')
}

function header_(sheet, row, labels) {
  sheet.getRange(row, 1, 1, labels.length).setValues([labels])
    .setBackground('#193857').setFontColor('#ffffff').setFontWeight('bold')
  sheet.setRowHeight(row, 34)
  sheet.setFrozenRows(row)
}

function showLogin() {
  const html = HtmlService.createHtmlOutput(`
    <style>
      body{font:14px Arial;color:#193857;margin:18px}
      input,button{box-sizing:border-box;padding:10px;width:100%;margin:5px 0 14px;border:1px solid #bdcdda;border-radius:6px}
      button{background:#193857;color:white;cursor:pointer;margin-bottom:3px}
      #status{color:#aa3423}
    </style>
    <form>
      <label>HTTPS-адрес Gateway<input type="url" name="url" placeholder="https://…trycloudflare.com" required></label>
      <label>Email<input type="email" name="email" required></label>
      <label>Пароль<input type="password" name="password" minlength="8" required></label>
      <button>Войти</button><button value="register">Зарегистрироваться</button>
      <p id="status"></p>
    </form>
    <script>
      document.querySelector('form').onsubmit = function(e) {
        e.preventDefault()
        const data = Object.fromEntries(new FormData(this))
        this.password.value = ''
        document.getElementById('status').textContent = 'Подключение…'
        google.script.run.withSuccessHandler(() => google.script.host.close())
          .withFailureHandler(err => document.getElementById('status').textContent = err.message)
          .signIn(data, e.submitter.value === 'register')
      }
    </script>`)
  SpreadsheetApp.getUi().showModalDialog(html.setWidth(390).setHeight(395), 'CashCraft')
}

function signIn(data, register) {
  const url = data.url.trim().replace(/\/+$/, '')
  if (!/^https:\/\/[a-z0-9.-]+(:\d+)?$/i.test(url)) throw new Error('Проверьте HTTPS-адрес Gateway')
  const result = request_(url + '/api/auth/' + (register ? 'register' : 'login'),
    {email: data.email, password: data.password})
  if (!result.access_token) throw new Error('Сервис не вернул токен')
  PropertiesService.getUserProperties().setProperties({baseURL: url, accessToken: result.access_token})
  SpreadsheetApp.getActive().toast('Вход выполнен')
}

function logout() {
  const props = PropertiesService.getUserProperties()
  props.deleteProperty('accessToken')
  props.deleteProperty('baseURL')
}

function request_(url, body, token) {
  const options = {method: body ? 'post' : 'get', muteHttpExceptions: true, followRedirects: false}
  if (token) options.headers = {Authorization: 'Bearer ' + token}
  if (body) {
    options.contentType = 'application/json'
    options.payload = JSON.stringify(body)
  }
  const response = UrlFetchApp.fetch(url, options)
  const code = response.getResponseCode()
  if (code === 401 && token) throw new Error('Войдите заново через меню CashCraft')
  let result
  try {
    result = JSON.parse(response.getContentText())
  } catch (e) {
    throw new Error('Проверьте адрес и доступность Gateway. HTTP ' + code)
  }
  if (code < 200 || code >= 300) throw new Error(result.error || 'HTTP ' + code)
  return result
}

function api_(path, body) {
  const config = PropertiesService.getUserProperties().getProperties()
  if (!config.accessToken) throw new Error('Войдите через меню CashCraft')
  return request_(config.baseURL + '/api/' + path, body, config.accessToken)
}

function date_(value) {
  if (value instanceof Date) {
    return Utilities.formatDate(value, SpreadsheetApp.getActive().getSpreadsheetTimeZone(), 'yyyy-MM-dd')
  }
  if (/^\d{4}-\d{2}-\d{2}$/.test(String(value))) return String(value)
  throw new Error('Введите дату в формате ГГГГ-ММ-ДД')
}

function sendRow(e) {
  const cell = e.range
  const sheet = cell.getSheet()
  const name = sheet.getName()
  const row = cell.getRow()
  const tx = name === TX
  const column = tx ? 5 : 3
  if ((!tx && name !== BUDGET) || row < 2 || cell.getColumn() !== column || e.value !== 'TRUE') return
  const lock = LockService.getDocumentLock()
  lock.waitLock(15000)
  try {
    const status = sheet.getRange(row, column + 1)
    if (!cell.isChecked() || (tx && String(status.getValue()).startsWith('Записано #'))) return
    const fields = sheet.getRange(row, 1, 1, column - 1).getValues()[0]
    const category = String(fields[tx ? 1 : 0]).trim()
    const amount = fields[tx ? 2 : 1]
    if (!category || typeof amount !== 'number' || amount <= 0) throw new Error('Проверьте категорию и сумму')
    if (tx) {
      const result = api_('transactions', {amount, category, description: String(fields[3]), date: date_(fields[0])})
      status.setValue('Записано #' + result.id)
    } else {
      api_('budgets', {category, limit: amount})
      status.setValue('Бюджет обновлён')
    }
  } catch (err) {
    sheet.getRange(row, column + 1).setValue('Ошибка. ' + err.message)
  } finally {
    cell.uncheck()
    SpreadsheetApp.flush()
    lock.releaseLock()
  }
}

function refreshReport() {
  const book = SpreadsheetApp.getActive()
  const sheet = book.getSheetByName(REPORT)
  if (!sheet) throw new Error('Сначала настройте листы')
  const from = date_(sheet.getRange('B1').getValue())
  const to = date_(sheet.getRange('D1').getValue())
  const report = api_('reports/summary?details=true&from=' + from + '&to=' + to)
  const rows = report.categories.map(c => [
    c.category.startsWith('=') ? "'" + c.category : c.category, c.total,
    c.budget == null ? '' : c.budget, c.percent == null ? '' : c.percent / 100
  ])
  if (rows.length + 4 > sheet.getMaxRows()) sheet.insertRowsAfter(sheet.getMaxRows(), rows.length + 4 - sheet.getMaxRows())
  sheet.getRange('A5:D').clearContent()
  sheet.getRange('B2').setValue(report.total)
  if (rows.length) sheet.getRange(5, 1, rows.length, 4).setValues(rows)
  book.setActiveSheet(sheet)
  book.toast('Отчёт обновлён')
}
