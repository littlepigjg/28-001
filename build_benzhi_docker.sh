#!/bin/bash

# 构建脚本：./build_benzhi_docker.sh [镜像名] [标签] [平台]
# 默认参数：镜像名=privacy-mask，标签=latest，平台=linux/amd64

IMAGE_NAME="${1:-privacy-mask}"
TAG="${2:-latest}"
PLATFORM="${3:-linux/amd64}"

echo "============================================"
echo "  数据脱敏与加密服务 - Docker 构建脚本"
echo "============================================"
echo ""
echo "镜像名: ${IMAGE_NAME}"
echo "标签:   ${TAG}"
echo "平台:   ${PLATFORM}"
echo ""

# 检查 Docker 是否可用
if ! command -v docker &> /dev/null; then
    echo "[错误] Docker 未安装或不在 PATH 中"
    exit 1
fi

if ! docker info &> /dev/null 2>&1; then
    echo "[错误] Docker 守护进程未运行"
    exit 1
fi

echo "[信息] Docker 环境检查通过"

# 获取脚本所在目录
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# 构建镜像
echo "[信息] 开始构建镜像..."
docker build \
    --platform "${PLATFORM}" \
    -f "${SCRIPT_DIR}/benzhi.Dockerfile" \
    -t "${IMAGE_NAME}:${TAG}" \
    "${SCRIPT_DIR}"

if [ $? -ne 0 ]; then
    echo "[错误] 镜像构建失败"
    exit 1
fi

echo ""
echo "============================================"
echo "  构建成功！"
echo "============================================"
echo ""
echo "镜像信息："
docker images | grep "${IMAGE_NAME}"
echo ""
echo "运行示例："
echo "  # 本地运行"
echo "  docker run -d -p 8080:8080 ${IMAGE_NAME}:${TAG}"
echo ""
echo "  # 带数据卷运行"
echo "  docker run -d -p 8080:8080 -v /path/to/data:/app/data ${IMAGE_NAME}:${TAG}"
echo ""
echo "  # 查看日志"
echo "  docker logs -f <容器ID>"
echo ""
echo "  # 停止容器"
echo "  docker stop <容器ID>"
echo ""
echo "API 访问："
echo "  健康检查: http://localhost:8080/health"
echo "  就绪检查: http://localhost:8080/ready"
echo "  API 文档: http://localhost:8080/static/index.html"
