#!/bin/bash

# ============================================
#  Git Worktree 分支创建脚本 - 第一级
#  在仓库根目录运行，从远程 URL 提取 XX-CC，创建 N 个 XX-CC-bugN 分支
#  用法：在主仓库目录运行，输入数量即可创建对应分支
# ============================================

if ! git rev-parse --git-dir > /dev/null 2>&1; then
    echo "[ERROR] 当前目录不是 Git 仓库"
    exit 1
fi

ORIG_DIR="$(pwd)"
CURRENT_BRANCH="$(git rev-parse --abbrev-ref HEAD)"
SCRIPT_PATH="$(readlink -f "${BASH_SOURCE[0]}")"
SCRIPT_DIR="$(dirname "$SCRIPT_PATH")"

# 从远程 URL 提取仓库名作为基础名称
REMOTE_URL="$(git remote get-url origin 2>/dev/null || echo "")"
if [[ -n "$REMOTE_URL" ]]; then
    BASE_NAME="$(basename "$REMOTE_URL" .git)"
    BASE_NAME="${BASE_NAME##*/}"
else
    BASE_NAME="$(basename "$(pwd)")"
    echo "[WARN] 未找到远程 origin，使用目录名: $BASE_NAME"
fi

echo "当前分支: $CURRENT_BRANCH"
echo "远程仓库: $REMOTE_URL"
echo "基础名称: $BASE_NAME"
echo

read -p "请输入要创建的 bug 分支数量: " COUNT

if ! [[ "$COUNT" =~ ^[0-9]+$ ]] || [ "$COUNT" -le 0 ]; then
    echo "[ERROR] 请输入大于 0 的正整数"
    exit 1
fi

PARENT_DIR="$(dirname "$ORIG_DIR")"

echo
echo "将基于分支 '$CURRENT_BRANCH' 创建 $COUNT 个 bug 分支："
echo "============================================================"

SUCCESS=0
FAIL=0
SKIP=0

for ((i=1; i<=COUNT; i++)); do
    NEW_BRANCH="${BASE_NAME}-bug${i}"
    NEW_DIR="${PARENT_DIR}/${NEW_BRANCH}"

    if git show-ref --verify --quiet "refs/heads/$NEW_BRANCH" 2>/dev/null; then
        if git worktree list 2>/dev/null | grep -q "$NEW_BRANCH"; then
            echo "[SKIP] 分支 '$NEW_BRANCH' 已存在且有 worktree，跳过"
            ((SKIP++))
            continue
        else
            echo "[INFO] 分支 '$NEW_BRANCH' 存在但无 worktree，重建 worktree"
            if ! git worktree add "$NEW_DIR" "$NEW_BRANCH"; then
                echo "✗ 重建 worktree 失败"
                ((FAIL++))
                continue
            fi
            echo "✓ worktree 重建成功"
            ((SUCCESS++))
            continue
        fi
    fi

    if [ -d "$NEW_DIR" ]; then
        echo "[SKIP] 目录 '$NEW_DIR' 已存在但分支不存在，删除残留目录后重建"
        rm -rf "$NEW_DIR"
    fi

    echo -n "[CREATE] $NEW_BRANCH ... "

    # 创建 worktree（显示错误信息便于调试）
    if ! git worktree add -b "$NEW_BRANCH" "$NEW_DIR" "$CURRENT_BRANCH"; then
        echo "✗ 创建失败"
        echo "  错误: 无法创建 worktree，请检查目录权限或 git 状态"
        ((FAIL++))
        continue
    fi

    # 复制 color_branch.sh 到新分支并提交（使用子 shell 隔离）
    if [ -f "${SCRIPT_DIR}/color_branch.sh" ]; then
        cp "${SCRIPT_DIR}/color_branch.sh" "$NEW_DIR/"
        chmod +x "$NEW_DIR/color_branch.sh"
        (cd "$NEW_DIR" && \
         git add color_branch.sh && \
         git commit -m "add color_branch.sh for creating red/green sub-branches" 2>/dev/null) || true
    else
        echo "  [WARN] color_branch.sh 不存在，跳过复制"
    fi

    # 推送到远程
    echo -n "✓ 创建成功, 推送中... "
    if git push origin "$NEW_BRANCH" 2>/dev/null; then
        echo "✓ 推送成功"
        ((SUCCESS++))
    else
        echo "⚠ 推送失败（worktree 已创建但远程无此分支，可重新运行脚本重试）"
        ((SUCCESS++))
    fi
done

echo "============================================================"
echo "完成！成功: ${SUCCESS}, 跳过: ${SKIP}, 失败: ${FAIL}"
echo
echo "📂 目录结构："
for ((i=1; i<=COUNT; i++)); do
    NEW_BRANCH="${BASE_NAME}-bug${i}"
    if git show-ref --verify --quiet "refs/heads/$NEW_BRANCH" 2>/dev/null; then
        echo "   ${PARENT_DIR}/${NEW_BRANCH}/  (分支: $NEW_BRANCH)"
    fi
done

echo
echo "💡 下一步：进入任意 bug 分支目录，运行 ./color_branch.sh 创建 red/green 分支"
