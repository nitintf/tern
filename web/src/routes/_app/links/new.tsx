import { createFileRoute } from "@tanstack/react-router";
import { CreateLinkPage } from "@/features/links";

export const Route = createFileRoute("/_app/links/new")({ component: CreateLinkPage });
