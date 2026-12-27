#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
# SPDX-License-Identifier: GPL-3.0-only
#
# Fails when a binary is larger than the budget in
# scripts/binary_size_budget.txt. The binary grew from 13 MB to 24 MB over
# three months with nothing to notice it; raising the budget is allowed,
# but it is a line in a diff that says why.
#
# usage: scripts/size_budget.sh BINARY
set -euo pipefail

binary="${1:?usage: size_budget.sh BINARY}"
budget="$(grep -v '^#' "${BASH_SOURCE[0]%/*}/binary_size_budget.txt" | tr -d '[:space:]')"
if [[ ! "$budget" =~ ^[1-9][0-9]*$ ]]; then
  echo "size budget: '$budget' is not a number of bytes" >&2
  exit 2
fi
size="$(wc -c < "$binary" | tr -d '[:space:]')"
if ((size > budget)); then
  echo "size budget: $binary is $size bytes, $((size - budget)) over the budget of $budget" >&2
  exit 1
fi
echo "size budget: $binary is $size bytes, within the budget of $budget"
