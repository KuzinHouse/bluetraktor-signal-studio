import tarfile,tempfile,subprocess,pathlib
with tempfile.TemporaryDirectory(prefix='studio-check-') as tmp:
 with tarfile.open('SignalStudio-v3-Linux-x64.tar.gz') as archive:archive.extractall(tmp,filter='data')
 d=pathlib.Path(tmp)/'SignalStudio'
 subprocess.run(['python3','reports/verify-visibility.py'],cwd=d,check=True)
 for mode in ['wire','usepi']:
  run=subprocess.run(['bash','run-lab.sh',mode],cwd=d,text=True,capture_output=True)
  pathlib.Path('reports/pack-'+mode+'.log').write_text(run.stdout+run.stderr)
  print(mode,run.returncode,(run.stdout+run.stderr)[-650:])
