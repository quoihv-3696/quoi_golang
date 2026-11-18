#!/usr/bin/env bash
# Kiểm số migration của backend/migrations và notification-service/migrations (CI chạy trên mọi PR):
#   1. Mỗi version chỉ thuộc một migration (hai nhánh cùng tạo 000014_* thì sau khi merge sẽ trùng số).
#   2. Migration mới so với BASE (mặc định origin/master) phải có version lớn hơn version lớn nhất trên BASE: nhánh tạo
#      migration trước khi master có migration mới hơn thì phải đổi số lúc rebase, không để chạy lùi.
#   3. Migration đã có trên BASE không được sửa, xóa hay đổi tên (đã chạy ở DB nào đó thì đổi file không có tác dụng,
#      còn xóa / đổi số thì golang-migrate không tìm thấy version đang ghi trong schema_migrations).
# Dùng: scripts/check-migration-versions.sh [BASE]. Cần lịch sử git của BASE (CI: actions/checkout với fetch-depth: 0).
set -euo pipefail

base="${1:-origin/master}"
if ! git rev-parse --verify --quiet "$base^{commit}" >/dev/null; then
  echo "không tìm thấy $base: cần lịch sử git đầy đủ (git fetch origin master, CI: fetch-depth: 0)" >&2
  exit 2
fi
merge_base="$(git merge-base "$base" HEAD)"
status=0

# migrations <ref|""> <dir>: in "version name" của mỗi migration (bỏ hậu tố .up.sql / .down.sql), ref rỗng = cây làm việc.
migrations() {
  if [ -z "$1" ]; then
    find "$2" -maxdepth 1 -name '*.sql' -exec basename {} \; 2>/dev/null
  else
    git ls-tree --name-only "$1" -- "$2/" 2>/dev/null | xargs -n1 basename 2>/dev/null | grep '\.sql$' || true
  fi | sed -E 's/\.(up|down)\.sql$//' | sort -u | sed -E 's/^([0-9]+)_/\1 /'
}

for dir in backend/migrations notification-service/migrations; do
  [ -d "$dir" ] || continue
  current="$(migrations "" "$dir")"

  dup="$(printf '%s\n' "$current" | awk 'NF {print $1}' | sort | uniq -d)"
  if [ -n "$dup" ]; then
    for v in $dup; do
      echo "$dir: version $v trùng: $(printf '%s\n' "$current" | awk -v v="$v" '$1 == v {printf "%s_%s ", $1, $2}')" >&2
    done
    status=1
  fi

  on_base="$(migrations "$base" "$dir")"
  max_base="$(printf '%s\n' "$on_base" | awk 'NF {v = $1 + 0; if (v > m) m = v} END {print m + 0}')"
  added="$(comm -13 <(printf '%s\n' "$on_base" | awk 'NF' | sort) <(printf '%s\n' "$current" | awk 'NF' | sort))"
  while read -r version name; do
    [ -n "$version" ] || continue
    if [ $((10#$version)) -le "$max_base" ]; then
      echo "$dir: ${version}_${name} mới nhưng version không lớn hơn version lớn nhất trên $base ($max_base): đổi số" >&2
      status=1
    fi
  done <<<"$added"

  # --no-renames: đổi tên hiện thành xóa (D) + thêm, nên đổi số migration đã merge cũng bị bắt.
  changed="$(git diff --name-only --no-renames --diff-filter=MD "$merge_base" -- "$dir" | grep '\.sql$' || true)"
  if [ -n "$changed" ]; then
    printf '%s: migration đã merge bị sửa / xóa / đổi tên (tạo migration mới thay vì sửa):\n%s\n' "$dir" "$changed" >&2
    status=1
  fi
done

[ "$status" -eq 0 ] && echo "migration: version không trùng, migration mới đánh số sau $base"
exit "$status"
