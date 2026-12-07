package index

import "testing"

func TestLayerPlacesUnknownScriptsByImports(t *testing.T) {
	cases := []struct{ file, content, want string }{
		{"lib/prisma.ts", `import { PrismaClient } from "@prisma/client"`, "transport"},
		{"server/index.js", `const express = require("express")`, "transport"},
		{"route.ts", "export async function PUT(request) {}", "transport"},
		{"src/hooks/useOrders.ts", `import { useState } from "react"`, "frontend"},
		{"src/util/format.ts", "export const formatDate = (d) => d", "unknown"},
		{"models/order.js", `const mongoose = require('mongoose')`, "transport"},
		{"db/client.ts", `import { drizzle } from "drizzle-orm/node-postgres"`, "transport"},
		{"lib/session.ts", `import { cookies } from "next/headers"`, "transport"},
		{"hooks/useNav.ts", `import { useRouter } from "next/navigation"`, "frontend"},
		// A client directive wins over a package also used on the server.
		{"lib/auth.ts", "'use client'\nimport { signIn } from \"next-auth/react\"", "frontend"},
		// Path facts still decide first, so the layers of indexed
		// repositories (and their embeddings) do not move.
		{"frontend/src/lib/api.ts", `import { useState } from "react"`, "frontend"},
		{"app/api/orders/route.ts", `import { NextResponse } from "next/server"`, "application"},
		{"cmd/tool/main.go", `import "github.com/x/express"`, "unknown"},
	}
	for _, tc := range cases {
		if got := layer(tc.file, tc.content); got != tc.want {
			t.Errorf("layer(%q) = %q, want %q", tc.file, got, tc.want)
		}
	}
}
