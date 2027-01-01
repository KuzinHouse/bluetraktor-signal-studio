from playwright.sync_api import sync_playwright,expect
with sync_playwright() as pw:
 b=pw.chromium.launch(channel='msedge',headless=True)
 p=b.new_page(viewport={'width':1100,'height':810});p.set_default_timeout(7000)
 errors=[];p.on('pageerror',lambda e:errors.append(str(e)))
 p.goto('http://127.0.0.1:8743');l=p.locator;l('.catalogTile').first.wait_for()
 l('#uaOpen').click();expect(l('#uaState')).to_contain_text('Остановлен')
 p.screenshot(path='reports/ua-main.png')
 def tab(k):l('[data-ua='+k+']').click()
 l('#uaScope').select_option('picked');l('#uaScenario').select_option('cycle')
 l('#uaPort').fill('4854');l('#uaPeriod').fill('20')
 tab('security');l('#uaAuth').select_option('password');expect(l('#uaProtection')).to_have_value('encrypt')
 l('#uaPassword').fill('profile-secret-test');tab('connect')
 l('#uaSave').click();l('#uaProfileName').fill('Test');l('#uaConfirmSave').click()
 assert 'profile-secret-test' not in p.evaluate('JSON.stringify(localStorage)')
 l('#uaProfile').select_option('default');l('#uaProfile').select_option('profile:Test')
 expect(l('#uaPassword')).to_have_value('');expect(l('#uaPort')).to_have_value('4854')
 tab('security');l('#uaAuth').select_option('anonymous');l('#uaProtection').select_option('local')
 tab('limits');l('#uaAction').click();expect(l('#uaState')).to_contain_text('Работает')
 try:
  expect(l('#uaPort')).to_be_disabled()
  tab('nodes');l('#uaSearch').fill('ns=');expect(l('#uaResults')).not_to_be_empty()
  tab('monitor');expect(l('#uaStats')).to_contain_text('7');p.screenshot(path='reports/ua-monitor.png')
  p.set_viewport_size({'width':375,'height':650})
  for k in ['security','limits','nodes','monitor','connect']:
   tab(k);p.screenshot(path='reports/ua-mobile-'+k+'.png')
   assert p.evaluate('[...document.querySelectorAll("dialog[open],dialog[open] #uaScroll")].every(x=>x.scrollWidth<=x.clientWidth+1)'),k
 finally:l('#uaAction').click()
 expect(l('#uaState')).to_contain_text('Остановлен')
 assert not errors,errors
 print('PASS profiles, secret exclusion, cycle start/stop, nodes, diagnostics and mobile tabs')
 b.close()

