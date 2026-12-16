#!/bin/bash
# Setup script to install git hooks
# Run this after cloning the repository

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
HOOKS_DIR="$PROJECT_ROOT/.git/hooks"

echo "🔧 Setting up git hooks..."

# Ensure hooks directory exists
mkdir -p "$HOOKS_DIR"

# Create pre-commit hook
cat > "$HOOKS_DIR/pre-commit" << 'EOF'
#!/bin/bash
# Pre-commit hook to run tests and linting
# This ensures code quality before commits

set -e

echo "🔍 Running pre-commit checks..."

# Check if we're in devbox environment
if ! command -v go &> /dev/null; then
    echo "⚠️  Warning: Go not found. Make sure you're in devbox shell."
    echo "   Run: devbox shell"
    exit 1
fi

# Run tests
echo "🧪 Running tests..."
if ! go test ./...; then
    echo "❌ Tests failed. Please fix the failing tests before committing."
    exit 1
fi

# Run linting
echo "🔧 Running linter..."
if ! make lint; then
    echo "❌ Linting failed. Please fix linting errors before committing."
    exit 1
fi

echo "✅ All pre-commit checks passed!"
exit 0
EOF

# Make hook executable
chmod +x "$HOOKS_DIR/pre-commit"

echo "✅ Git hooks installed successfully!"
echo ""
echo "The pre-commit hook will now run:"
echo "  - go test ./..."
echo "  - make lint"
echo ""
echo "To skip hooks (not recommended): git commit --no-verify"

