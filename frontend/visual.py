"""From repo root, with bin/penggit, production frontend build, Chromium and Python Playwright installed: python frontend/visual.py"""
from pathlib import Path
import os, secrets, subprocess, sqlite3, tempfile, time, urllib.request, shutil, socket
from playwright.sync_api import sync_playwright

output = Path('reports/screenshots')
output.mkdir(exist_ok=True, parents=True)

def check(temp):
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=shutil.which('chromium'))
        p = browser.new_page(color_scheme='light')
        errors = []
        p.on('pageerror',lambda exc: errors.append(str(exc)))
        p.on('console',lambda msg:errors.append(msg.text) if msg.type=='error' else None)
        p.set_default_timeout(20000)
        def visit(path):
            p.goto(origin+path,wait_until='networkidle')
        def snap(name):
            p.evaluate('document.fonts.ready')
            w = p.evaluate('document.documentElement.scrollWidth-innerWidth')
            if w>0: errors.append(f'{name}: overflow {w}')
            p.screenshot(path=output/(name+'.jpg'),quality=90)
        visit('/')
        for width,height in [(1920,1080),(1366,768),(1180,820),(1024,768),(768,1024),(390,844),(1440,900)]:
            p.set_viewport_size(dict(width=width,height=height))
            snap('landing-'+str(width))
        visit('/login')
        snap('sign-in')
        visit('/register')
        snap('register')
        p.fill('[name="name"]','penguin')
        p.fill('[name=email]','penguin@example.test')
        p.fill('[name=password]',secrets.token_urlsafe(24))
        p.click('form button')
        p.wait_for_url('**/dashboard')
        with sqlite3.connect(temp/'penggit.db') as db:
            db.execute('update users set admin=1, verified=1 where name="penguin"')
        visit('/new')
        snap('create')
        p.fill('[name=name]','aurora')
        p.fill('[name=description]','Tools for exploring the Antarctic sky.')
        p.click('form button')
        p.wait_for_url('**/penguin/aurora')
        p.get_by_text('Push your first commit').wait_for()
        def post(path,data):
            res=p.request.post(origin+'/api/'+path,headers={'X-PengGit':'1'},data=data)
            assert res.ok, res.status
            return res.json()
        token=post('tokens',dict(days=1,scope='write',name='Local test'))['token']
        src=temp/'source'
        src.mkdir()
        ask=temp/'ask'
        ask.write_text('#!/bin/sh\nprintf "%s\\n" "$TEST_PASSWORD"\n')
        ask.chmod(0o700)
        def git(*args):
            return subprocess.check_output(['git', '-c','credential.helper=','-c','credential.username=penguin','-c','user.name=Penguin','-c','user.email=penguin@example.test',*args],cwd=src,env={**os.environ,'GIT_ASKPASS':str(ask),'TEST_PASSWORD':token})
        git('init','-b','main')
        (src/'README.md').write_text('# Aurora\n\nExplore the Antarctic sky with **Aurora**.\n\n## Getting started\n\nRun `npm install` and then `npm start`.\n')
        git('add','.')
        git('commit','-m','Start the project')
        (src/'src').mkdir()
        (src/'src/main.ts').write_text('export function display(latitude: number): string {\n  return latitude < 0 ? "Southern lights" : "Northern lights"\n}\n')
        git('add','.')
        git('commit','-m','Display the aurora by hemisphere')
        git('push',origin+'/penguin/aurora.git','main','HEAD:refs/heads/feature/sky')
        sha=git('rev-parse','HEAD').strip().decode()
        for route,name in [('/dashboard','dashboard'),('/settings','settings'),('/settings#tokens','tokens'),('/admin','admin'),('/penguin/aurora','repository'),('/penguin/aurora/blob/feature%2Fsky/src/main.ts','source'),('/penguin/aurora/commits/main','history'),('/penguin/aurora/commit/'+sha,'commit'),('/penguin/aurora/unknown','error-404')]:
            visit(route)
            snap(name)
            if name=='dashboard':assert '/ 1.0 GiB' in p.inner_text('body')
            if name=='repository':assert p.get_by_text('Getting started',exact=True).is_visible()
            if name=='source':assert 'Southern lights' in p.inner_text('pre')
            if name=='history':assert sha in p.inner_text('body')
            if name=='commit':assert 'Southern lights' in p.inner_text('pre')
            p.set_viewport_size(dict(width=390,height=844))
            snap(name+'-mobile')
            p.set_viewport_size(dict(width=1440,height=900))
        for code in (400,401,403,413,429,500,503):
            visit('/error/'+str(code))
            snap('error-'+str(code))
            assert 'PENGUIN_' in p.inner_text('body')
        visit('/settings')
        p.select_option('[name=language]','zh-TW')
        p.click('form button')
        p.get_by_text('儲存變更').wait_for()
        snap('settings-zh-TW')
        p.select_option('[name=language]','en')
        p.click('form button')
        p.get_by_text('Save changes').wait_for()
        p.emulate_media(color_scheme='dark')
        visit('/penguin/aurora')
        snap('dark')
        assert not errors, errors
        browser.close()
        print('Browser checks passed')

with tempfile.TemporaryDirectory() as folder:
    with socket.socket() as s:
        s.bind(('127.0.0.1',0))
        port=str(s.getsockname()[1])
    origin='http://127.0.0.1:'+port
    with subprocess.Popen(['bin/penggit'],env={key:os.environ[key] for key in ('HOME','PATH')}|dict(PENGGIT_PORT=port,PENGGIT_PUBLIC_URL=origin,PENGGIT_DATA_DIR=folder)) as proc:
        try:
            for _ in range(50):
                try:
                    urllib.request.urlopen(origin+'/healthz')
                    break
                except OSError:
                    time.sleep(.05)
            check(Path(folder))
        finally:
            proc.terminate()
