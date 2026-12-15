import type {} from "purrlucent/react";
import "purrlucent/tokens.css";
import "purrlucent/button";
import "purrlucent/sidebar";
import "purrlucent/dialog";
import "purrlucent/input";
import "purrlucent/textarea";
import "purrlucent/select";
import "purrlucent/checkbox";
import "purrlucent/date-picker";
import "purrlucent/file-input";
import "purrlucent/badge";
import "purrlucent/collapsible";
import { RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { getRouter } from "./router";
import "./styles.css";

const root = document.getElementById("root");
if (!root) throw new Error("Dashboard root element is missing.");
createRoot(root).render(
  <StrictMode>
    <RouterProvider router={getRouter()} />
  </StrictMode>,
);
