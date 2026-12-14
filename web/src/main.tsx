import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, RouterProvider } from "react-router";

import { App } from "./App";
import "./index.css";
import { SIGN_IN } from "./lib/feature";
import { installSession } from "./lib/session";
import { Home } from "./pages/Home";
import { SignIn } from "./pages/SignIn";

const queryClient = new QueryClient();

// Signing in sits behind its flag: while it is off the web shows what it showed before and sends
// no access token.
if (SIGN_IN) {
  installSession();
}

const router = createBrowserRouter(
  SIGN_IN
    ? [
        { path: "/", element: <Home /> },
        { path: "/sign-in", element: <SignIn /> },
      ]
    : [{ path: "/", element: <App /> }],
);

const root = document.getElementById("root");
if (root === null) {
  throw new Error("no #root element");
}

createRoot(root).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
);
