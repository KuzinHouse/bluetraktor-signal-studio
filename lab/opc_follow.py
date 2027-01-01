"""Run on a fresh disposable local panel without a generator session."""
from playwright.sync_api import sync_playwright,expect
with sync_playwright() as pw:
 b=pw.chromium.launch(channel='msedge',headless=True)
 p=b.new_page()
 p.goto('http://127.0.0.1:8738')
 l=p.locator
 p.set_default_timeout(12000)
 expect(l('#toggle')).to_be_enabled()
 assert not p.request.get('http://127.0.0.1:8738/status').json()['run']
 assert l('#target').evaluate('el=>el.selectedIndex')==0
 l('#toggle').click()
 p.wait_for_function('document.querySelector("#period").disabled')
 l('#uaOpen').click()
 expect(l('#uaState')).to_have_text('○ Остановлен')
 l('#uaScope').select_option('follow');l('#uaPort').fill('4842')
 l('#uaAction').click();expect(l('#uaState')).to_have_text('● Работает')
 expect(l('#uaStats')).to_contain_text('7 переменных')
 p.wait_for_timeout(1400)
 print(l('#uaFrames').inner_text())
 p.keyboard.press('Escape')
 l('#toggle').click()
 p.wait_for_function('!document.querySelector("#period").disabled')
 l('#uaOpen').click();expect(l('#uaState')).to_have_text('○ Остановлен')
 print('PASS follow, seven channels, auto stop')
 b.close()
