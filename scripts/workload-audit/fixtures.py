"""Original v1.1 audit fixture definitions, retained independently of old measured results."""
import json,base64
BUILD_FILES={'node/pass.cjs': "const {test}=require('node:test');const "
                  "assert=require('node:assert/strict');\n"
                  "for(let i=0;i<100;i++){test('node case "
                  "'+String(i).padStart(3,'0'),()=>assert.equal(i+i,i*2));}\n",
 'node/fail.cjs': "const {test}=require('node:test');const "
                  "assert=require('node:assert/strict');\n"
                  "for(let i=0;i<100;i++){test('node record "
                  "'+String(i).padStart(3,'0'),()=>{assert.equal(i+i,i*2);if(i===65) "
                  "assert.fail('NODE_SENTINEL_FAIL_65')});}\n",
 'node/noisy.cjs': "const {test}=require('node:test');\n"
                   "test('noisy validation fixture',()=>{for(let "
                   "i=0;i<250;i++) console.log('validated record batch "
                   "successfully');throw new Error('NODE_UNIQUE_99');});\n",
 'node/quiet.cjs': "const {test}=require('node:test');const "
                   "assert=require('node:assert/strict');\n"
                   "test('addition',()=>assert.equal(3+4,7));\n",
 'py/test_matrix.py': 'import pytest\n'
                      '@pytest.mark.parametrize("n",range(100),ids=lambda n: '
                      'f"python_case_{n:03}")\n'
                      'def test_product(n):\n'
                      '    assert n+n == n*2\n'
                      '@pytest.mark.parametrize("n",range(10))\n'
                      'def test_sqrt(n):\n'
                      '    assert n*n>=0\n',
 'py/test_fail.py': 'import pytest\n'
                    '@pytest.mark.parametrize("n",range(100),ids=lambda n: '
                    'f"python_record_{n:03}")\n'
                    'def test_product(n):\n'
                    '    assert n+n == n*2\n'
                    '    if n == 65:\n'
                    '        pytest.fail("PY_SENTINEL_FAIL_65")\n',
 'go/go.mod': 'module example.local/matrix\n\ngo 1.21\n',
 'go/math.go': 'package matrix\nfunc Double(x int) int {return x+x}\n',
 'go/math_test.go': 'package matrix\n'
                    'import ("testing";"fmt";"os")\n'
                    'func TestTable(t *testing.T) {\n'
                    '    for i:=0;i<100;i++ {\n'
                    '        t.Run(fmt.Sprintf("go_case_%03d",i),func(t '
                    '*testing.T){\n'
                    '            if Double(i)!=2*i{t.Fatal("inconsistent")}\n'
                    '            if i==65 && '
                    'os.Getenv("MATRIX_FAIL")=="1"{t.Fatal("GO_SENTINEL_FAIL_65")}\n'
                    '        })\n'
                    '    }\n'
                    '}\n',
 'ts/tsconfig.json': '{"compilerOptions": {"strict": true, "noEmit": true, '
                     '"pretty": false}, "include": ["*.ts"]}',
 'ts/ok.ts': 'export const value: number = 3;\n',
 'ts/bad.ts': 'export const value000: number = "distinct_000";\n'
              'export const value001: number = "distinct_001";\n'
              'export const value002: number = "distinct_002";\n'
              'export const value003: number = "distinct_003";\n'
              'export const value004: number = "distinct_004";\n'
              'export const value005: number = "distinct_005";\n'
              'export const value006: number = "distinct_006";\n'
              'export const value007: number = "distinct_007";\n'
              'export const value008: number = "distinct_008";\n'
              'export const value009: number = "distinct_009";\n'
              'export const value010: number = "distinct_010";\n'
              'export const value011: number = "distinct_011";\n'
              'export const value012: number = "distinct_012";\n'
              'export const value013: number = "distinct_013";\n'
              'export const value014: number = "distinct_014";\n'
              'export const value015: number = "distinct_015";\n'
              'export const value016: number = "distinct_016";\n'
              'export const value017: number = "distinct_017";\n'
              'export const value018: number = "distinct_018";\n'
              'export const value019: number = "distinct_019";\n'
              'export const value020: number = "distinct_020";\n'
              'export const value021: number = "distinct_021";\n'
              'export const value022: number = "distinct_022";\n'
              'export const value023: number = "distinct_023";\n'
              'export const value024: number = "distinct_024";\n'
              'export const value025: number = "distinct_025";\n'
              'export const value026: number = "distinct_026";\n'
              'export const value027: number = "distinct_027";\n'
              'export const value028: number = "distinct_028";\n'
              'export const value029: number = "distinct_029";\n'
              'export const value030: number = "distinct_030";\n'
              'export const value031: number = "distinct_031";\n'
              'export const value032: number = "distinct_032";\n'
              'export const value033: number = "distinct_033";\n'
              'export const value034: number = "distinct_034";\n'
              'export const value035: number = "distinct_035";\n'
              'export const value036: number = "distinct_036";\n'
              'export const value037: number = "distinct_037";\n'
              'export const value038: number = "distinct_038";\n'
              'export const value039: number = "distinct_039";\n'
              'export const value040: number = "distinct_040";\n'
              'export const value041: number = "distinct_041";\n'
              'export const value042: number = "distinct_042";\n'
              'export const value043: number = "distinct_043";\n'
              'export const value044: number = "distinct_044";\n'
              'export const value045: number = "distinct_045";\n'
              'export const value046: number = "distinct_046";\n'
              'export const value047: number = "distinct_047";\n'
              'export const value048: number = "distinct_048";\n'
              'export const value049: number = "distinct_049";\n'
              'export const value050: number = "distinct_050";\n'
              'export const value051: number = "distinct_051";\n'
              'export const value052: number = "distinct_052";\n'
              'export const value053: number = "distinct_053";\n'
              'export const value054: number = "distinct_054";\n'
              'export const value055: number = "distinct_055";\n'
              'export const value056: number = "distinct_056";\n'
              'export const value057: number = "distinct_057";\n'
              'export const value058: number = "distinct_058";\n'
              'export const value059: number = "distinct_059";\n'
              'export const value060: number = "distinct_060";\n'
              'export const value061: number = "distinct_061";\n'
              'export const value062: number = "distinct_062";\n'
              'export const value063: number = "distinct_063";\n'
              'export const value064: number = "distinct_064";\n'
              'export const value065: number = "distinct_065";\n'
              'export const value066: number = "distinct_066";\n'
              'export const value067: number = "distinct_067";\n'
              'export const value068: number = "distinct_068";\n'
              'export const value069: number = "distinct_069";\n'
              'export const value070: number = "distinct_070";\n'
              'export const value071: number = "distinct_071";\n'
              'export const value072: number = "distinct_072";\n'
              'export const value073: number = "distinct_073";\n'
              'export const value074: number = "distinct_074";\n'
              'export const value075: number = "distinct_075";\n'
              'export const value076: number = "distinct_076";\n'
              'export const value077: number = "distinct_077";\n'
              'export const value078: number = "distinct_078";\n'
              'export const value079: number = "distinct_079";\n'
              'export const value080: number = "distinct_080";\n'
              'export const value081: number = "distinct_081";\n'
              'export const value082: number = "distinct_082";\n'
              'export const value083: number = "distinct_083";\n'
              'export const value084: number = "distinct_084";\n'
              'export const value085: number = "distinct_085";\n'
              'export const value086: number = "distinct_086";\n'
              'export const value087: number = "distinct_087";\n'
              'export const value088: number = "distinct_088";\n'
              'export const value089: number = "distinct_089";\n'
              'export const value090: number = "distinct_090";\n'
              'export const value091: number = "distinct_091";\n'
              'export const value092: number = "distinct_092";\n'
              'export const value093: number = "distinct_093";\n'
              'export const value094: number = "distinct_094";\n'
              'export const value095: number = "distinct_095";\n'
              'export const value096: number = "distinct_096";\n'
              'export const value097: number = "distinct_097";\n'
              'export const value098: number = "distinct_098";\n'
              'export const value099: number = "distinct_099";\n',
 'ts/package.json': '{\n'
                    '  "private": true,\n'
                    '  "scripts": {\n'
                    '    "build": "tsc --noEmit"\n'
                    '  }\n'
                    '}',
 'tsgood/tsconfig.json': '{"compilerOptions": {"strict": true, "noEmit": '
                         'true}, "include": ["*.ts"]}',
 'tsgood/ok.ts': 'export const x: number = 42;'}
# Isolate pytest rootdir from the owner's repository-wide pyproject.toml.
BUILD_FILES["py/pytest.ini"] = "[pytest]\ntestpaths = .\n"
AUTO_FILES={'package.json': '{"private": true, "scripts": {"build": "node build.cjs", '
                 '"test": "node data.cjs"}}',
 'build.cjs': 'for(let i=0;i<1200;i++){\n'
              'if(i===600){\n'
              'console.log("src/engine.cc:339: WARNING: narrowing '
              'conversion");\n'
              'console.log("FAIL integration_case");\n'
              'console.log("Assertion: expected 12, got 24");\n'
              'console.log("    at uniqueFunction (src/engine.cc:341:17)");\n'
              'console.log("completed selected-test count: 41");\n'
              '}\n'
              'console.log("Compiling package '
              'module-"+String(i).padStart(4,"0")+" from '
              'src/module-"+String(i).padStart(4,"0")+".cc");\n'
              '}\n'
              'process.exit(3)\n',
 'data.cjs': 'console.log("id,kind,result");\n'
             'for(let '
             'i=0;i<1200;i++)console.log("id-"+String(i).padStart(4,"0")+",test,ok");\n'}
def write_fixtures(root, files):
    for name, text in files.items():
        p=root/name
        p.parent.mkdir(parents=True,exist_ok=True)
        p.write_text(text,encoding="utf8")

BUILD_CASES=[
('Node quiet','node','node --test quiet.cjs',{},r'addition|tests 1|pass 1'),
('Node verbose pass','node','node --test pass.cjs',{},r'node case \d{3}'),
('Node verbose fail','node','node --test fail.cjs',{},r'NODE_SENTINEL_FAIL_65|node record 065'),
('Node noisy fail Tee','node','node --test noisy.cjs 2>&1 | Tee-Object -FilePath raw.txt',{},r'NODE_UNIQUE_99|noisy validation fixture'),
('pytest quiet','py','pytest -q test_matrix.py',{},r'110 passed'),
('pytest verbose pass','py','pytest -v test_matrix.py',{},r'python_case_\d{3}'),
('pytest verbose fail','py','pytest -v test_fail.py',{},r'PY_SENTINEL_FAIL_65|python_record_065|1 failed'),
('pytest unsupported flags','py','pytest -q -s test_fail.py',{},r'PY_SENTINEL_FAIL_65|1 failed'),
('Go build','go','go build ./...',{},None),
('Go test pass','go','go test -v ./...',{},r'go_case_\d{3}'),
('Go test fail','go','go test -v ./...',{'MATRIX_FAIL':'1'},r'GO_SENTINEL_FAIL_65|go_case_065'),
('TypeScript failure','ts','tsc --noEmit',{},r'bad\.ts\(\d+,\d+\): error TS\d+'),
('npm build failure','ts','npm run build',{},r'bad\.ts\(\d+,\d+\): error TS\d+'),
('TypeScript success','tsgood','tsc --noEmit',{},None),
]

def shuffled(mid, n=1200):
    rows=[f'Compiling package module-{i:04d} from src/module-{i:04d}.cc (object {i:04d})' for i in range(n)]
    rows[n//2:n//2]=mid
    return '\n'.join(rows)+'\n'
def run_stress(run):
    run('short test pass','PASS test_foo (0.005s)\nTest Suites: 1 passed, 1 total\nTests: 3 passed, 3 total\n', ['Tests: 3 passed'],expected='exact')
    run('adjacent repetition','PASS compiled same module\n'*250+'ERROR unique failing source.cpp:42\n', ['PASS compiled same module','ERROR unique failing source.cpp:42'])
    run('interleaved repetition',('RUN foo\nRUN bar\n')*300+'summary: 600 steps\n',['RUN foo','RUN bar','summary: 600 steps'])
    run('long unique compiler output',shuffled(['src/middle.cc:339: WARNING: narrowing conversion','src/middle.cc:340: WARN deprecated option','FAIL test_unique_mid','Assertion: expected 12, got 24','at uniqueFunction (src/middle.cc:341:17)','middle-only summary: 41 tests selected']),['src/middle.cc:339: WARNING: narrowing conversion','src/middle.cc:340: WARN deprecated option','FAIL test_unique_mid','Assertion: expected 12, got 24','at uniqueFunction (src/middle.cc:341:17)','middle-only summary: 41 tests selected'])
    run('long unique compiler with explicit error',shuffled(['src/middle.cc:342: error: use of undeclared identifier']),['src/middle.cc:342: error: use of undeclared identifier'])
    run('long unique compiler warning only',shuffled(['src/middle.cc:339: WARNING: narrowing conversion']),['src/middle.cc:339: WARNING: narrowing conversion'])
    run('large JSON',json.dumps([{'line':i,'message':'identical payload','id':f'id-{i:04d}'} for i in range(1000)])+'\n',['id-0500'],expected='exact')
    run('large JSONL','\n'.join(json.dumps({'line':i,'id':f'id-{i:04d}'}) for i in range(1000))+'\n',['id-0500'],expected='exact')
    run('large XML','<testsuites>\n'+'\n'.join(f'<testcase name="test-{i:04d}">ok</testcase>' for i in range(1000))+'\n</testsuites>\n',['test-0500'],expected='exact for structured data')
    run('large CSV','id,kind,result\n'+'\n'.join(f'id-{i:04d},test,ok' for i in range(1000))+'\n',['id-0500'],expected='exact for structured data')
    run('ANSI repetitions','\x1b[32mPASS repeated build step\x1b[0m\n'*250+'\x1b[31mFAIL special test\x1b[0m\n',['PASS repeated build step','FAIL special test'])
    run('Unicode repeated','✅ 測試成功 échec ignoré déjà-vu مرحبا 🐍\n'*200+'測試摘要 200 項成功\n',['測試成功','測試摘要 200 項成功'])
    run('Unicode unique','\n'.join(f'✅ 測試編號 {i:04d} 測試成功' for i in range(1200))+'\n',['測試編號 0600'])
    run('invalid UTF8',b'abc\xff\xfe\n'*500,expected='exact')
    run('binary NUL',b'abc\x00\x80'*700,expected='exact')
    run('long base64 line','starting upload test\n'+base64.b64encode(bytes((i*13+127)%256 for i in range(160000))).decode()+'\nfinished processing\n',['starting upload test','finished processing'])
    run('secret assignment synthetic','PASS repeated build step\n'*200+'API_KEY=FAKE_TEST_KEY_DO_NOT_USE\n',['API_KEY=FAKE_TEST_KEY_DO_NOT_USE'],expected='exact')
    run('secret bearer synthetic','PASS step\n'*250+'Authorization: Bearer fake-abcdefghijklmnopqrstuv-123456\n',['Authorization: Bearer fake-abcdefghijklmnopqrstuv-123456'],expected='exact')
    run('over 8 MiB',b'sample build line number 1234567890\n'*245000,expected='exact')
def run_auto_stress(run):
    run('npm build nonzero with warning and assertion details','npm run build',['src/engine.cc:339: WARNING: narrowing conversion','FAIL integration_case','Assertion: expected 12, got 24','at uniqueFunction (src/engine.cc:341:17)','completed selected-test count: 41'])
    run('npm test emits structured CSV','npm test',['id-0600'])

ROUTINE_FILES={'package.json': '{"private":true,"scripts":{"test":"node --test '
                 'workload.test.cjs"}}\n',
 'workload.test.cjs': "const test = require('node:test');\n"
                      "const assert = require('node:assert/strict');\n"
                      "test('job recovery', () => {\n"
                      "  for(let i=0;i<400;i++)console.log('INFO worker "
                      "initialized and queue available');\n"
                      "  console.log('WARNING: lease owner alpha held stale "
                      "generation 27');\n"
                      "  for(let i=0;i<200;i++)console.log('INFO worker "
                      "initialized and queue available');\n"
                      "  console.log('RETRY budget was exactly 3');\n"
                      "  assert.equal(3,4,'QUEUE-482: expected 4 recovered "
                      "jobs but received 3');\n"
                      '});\n'
                      "test('read side works', () => "
                      "{assert.equal('ready','ready')});\n"}
