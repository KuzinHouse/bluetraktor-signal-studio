"""Build with the optional typed decoder in a disposable vendored copy."""
import pathlib,shutil,subprocess,sys,tempfile
root=pathlib.Path(__file__).resolve().parent
args=sys.argv[1:]
with tempfile.TemporaryDirectory() as tmp:
 work=pathlib.Path(tmp)
 for f in [*root.glob('*.go'),root/'go.mod',root/'go.sum']:
  shutil.copyfile(f,work/f.name)
 subprocess.run(['go','mod','vendor'],cwd=work,check=True)
 shutil.copyfile(root/'notification.go.in',work/'vendor/github.com/gopcua/opcua/ua/typed_notification.go')
 if '-o' in args:
  i=args.index('-o')+1
  args[i]=str(pathlib.Path(args[i]).resolve())
 subprocess.run(['go',args[0],'-mod=vendor',*args[1:]],cwd=work,check=True)

