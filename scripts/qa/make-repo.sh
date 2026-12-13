#!/bin/sh
# Builds a throwaway repository for testing the Changes view by hand.
# Usage: scripts/qa/make-repo.sh NEW_DIR [changes|merge|rebase|history|jj]
# NEW_DIR must not exist yet: nothing is ever overwritten.
set -e
[ -n "$1" ] || { echo "usage: $0 NEW_DIR [changes|merge|rebase|history|jj]" >&2; exit 2; }
mode=${2:-changes}
mkdir -p "$(dirname "$1")"
mkdir "$1"
cd "$1"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
git init -q -b main
git config user.name "QA Tester"
git config user.email qa@example.invalid
git config core.autocrlf false

python3 - <<'PY'
import os
open('lines.txt', 'w').write(''.join(f'line {i}\n' for i in range(1, 61)))
open('keep.txt', 'w').write('keep\n')
open('gone.txt', 'w').write('will be deleted\n')
open('old-name.txt', 'w').write(''.join(f'rename me {i}\n' for i in range(10)))
open('crlf.txt', 'wb').write(b'a\r\nb\r\nc\r\n')
open('noeol.txt', 'wb').write(b'first\nlast without newline')
open('bin.dat', 'wb').write(bytes(range(256)) * 4)
open('run.sh', 'w').write('#!/bin/sh\necho hi\n')
open('.gitignore', 'w').write('ignored.env\nbuild/\n')
os.makedirs('dir/sub', exist_ok=True)
open('dir/sub/中文 文件.txt', 'w').write('一\n二\n三\n')
PY
git add -A
git commit -qm 'base files'
for n in 2 3 4 5; do printf 'note %s\n' "$n" >"note$n.txt"; git add -A; git commit -qm "add note$n"; done
git branch side HEAD~2

if [ "$mode" = history ]; then
	printf 'feature\n' >feature.txt
	git switch -q -c feature
	git add feature.txt
	git commit -qm 'add feature'
	git switch -q main
	printf 'note 6\n' >note6.txt
	git add note6.txt
	git commit -qm 'add note6'
	git merge -q --no-ff -m 'merge feature' feature
	git commit -q --allow-empty -m 'an empty commit'
	git tag v0.1
	git tag -a v0.2 -m 'annotated tag' HEAD~1
	git switch -q -c unmerged
	printf 'unmerged\n' >unmerged.txt
	git add unmerged.txt
	git commit -qm 'only on unmerged'
	git switch -q main
	for n in 7 8; do printf 'note %s\n' "$n" >"note$n.txt"; git add "note$n.txt"; git commit -qm "add note$n"; done
	# A remote on disk, so a push from the test app goes nowhere real.
	git init -q --bare "$PWD.remote.git"
	git remote add origin "$PWD.remote.git"
	git push -q -u origin main
	# A commit that only the reflog still reaches.
	printf 'lost\n' >lost.txt
	git add lost.txt
	git commit -qm 'dropped by a reset'
	git reset -q --hard HEAD~1
	printf 'note 7 staged\n' >note7.txt
	git add note7.txt
	printf 'note 8 unstaged\n' >note8.txt
	git status --short
	exit 0
fi

if [ "$mode" = merge ] || [ "$mode" = rebase ]; then
	git switch -q -c other
	printf 'theirs\n' >keep.txt
	printf 'theirs note\n' >note2.txt
	git commit -qam 'other side'
	git switch -q main
	printf 'ours\n' >keep.txt
	git rm -q note2.txt
	git add keep.txt
	git commit -qm 'main side'
	if [ "$mode" = merge ]; then
		git merge other >/dev/null 2>&1 || true
	else
		# A staged and an unstaged change that the rebase has to set aside.
		printf 'note 3 staged\n' >note3.txt
		git add note3.txt
		printf 'note 4 unstaged\n' >note4.txt
		git rebase --autostash other >/dev/null 2>&1 || true
	fi
	git status --short
	exit 0
fi

python3 - <<'PY'
import os
L = [f'line {i}\n' for i in range(1, 61)]
L[1] = 'line 2 CHANGED top\n'
L.insert(3, 'inserted near top\n')
L[30] = 'line 30 CHANGED middle\n'
L[55] = 'line 55 CHANGED bottom\n'
del L[58]
open('lines.txt', 'w').write(''.join(L))
open('crlf.txt', 'wb').write(b'a\r\nB changed\r\nc\r\nd\r\n')
open('noeol.txt', 'wb').write(b'first\nlast changed, still no newline')
open('bin.dat', 'wb').write(bytes(reversed(range(256))) * 4)
open('dir/sub/中文 文件.txt', 'w').write('一\n二 改\n三\n四\n')
open('untracked.txt', 'w').write('brand new\nsecond line\n')
open('dir/untracked nested.txt', 'w').write('nested new\n')
open('odd [1].txt', 'w').write('a name that is also a pathspec pattern\n')
open('odd 1.txt', 'w').write('the file that pattern would match\n')
open('ignored.env', 'w').write('SECRET=local\n')
os.makedirs('build', exist_ok=True)
open('build/out.o', 'w').write('artifact\n')
os.chmod('run.sh', 0o755)
os.remove('gone.txt')
os.symlink('keep.txt', 'link')
PY
git mv old-name.txt new-name.txt
# Partly staged: the index and the file differ, in both directions.
printf 'note 5\nstaged line\n' >note5.txt
git add note5.txt
printf 'note 5\nstaged line\nunstaged line\n' >note5.txt
[ "$mode" = jj ] && jj git init --colocate >/dev/null 2>&1
git status --short
