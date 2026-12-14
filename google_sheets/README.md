# Интеграция с Google Таблицами

## Настройка

1. Создайте новую Google Таблицу.
2. Откройте **Extensions → Apps Script**.
3. Вставьте код ниже, замените `BASE_URL` на адрес вашего API.
4. Запустите `onOpen` → появятся меню "GOfinance".

## Скрипт

```javascript
const BASE_URL = 'http://localhost:8080';
const TOKEN = 'ваш-jwt-токен';

function addTransaction() {
  const sheet = SpreadsheetApp.getActiveSheet();
  const row = sheet.getActiveRange().getRow();
  const amount = sheet.getRange(row, 1).getValue();
  const category = sheet.getRange(row, 2).getValue();
  const desc = sheet.getRange(row, 3).getValue();
  const date = sheet.getRange(row, 4).getValue();

  const resp = UrlFetchApp.fetch(BASE_URL + '/api/transactions', {
    method: 'post',
    headers: { 
      'Authorization': 'Bearer ' + TOKEN, 
      'Content-Type': 'application/json' 
    },
    payload: JSON.stringify({ 
      amount: amount, 
      category: category, 
      description: desc, 
      date: Utilities.formatDate(date, 'UTC', 'yyyy-MM-dd') 
    })
  });
  Logger.log(resp.getContentText());
}

function loadReport() {
  const resp = UrlFetchApp.fetch(BASE_URL + '/api/reports/summary?from=2026-01-01&to=2026-12-31', {
    headers: { 'Authorization': 'Bearer ' + TOKEN }
  });
  const data = JSON.parse(resp.getContentText());
  const sheet = SpreadsheetApp.getActiveSheet();
  let row = 1;
  for (const [cat, sum] of Object.entries(data)) {
    sheet.getRange(row, 1).setValue(cat);
    sheet.getRange(row, 2).setValue(sum);
    row++;
  }
}

function onOpen() {
  SpreadsheetApp.getUi().createMenu('GOfinance')
    .addItem('Add Transaction', 'addTransaction')
    .addItem('Load Report', 'loadReport')
    .addToUi();
}