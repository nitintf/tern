import { z } from "zod";
import { LOGIN_CODE_LENGTH } from "@/lib/limits";

// Messages are i18n keys; FormMessage translates them.

export const emailSchema = z.object({
  email: z.string().trim().min(1, "auth:validation.emailRequired").pipe(z.email("auth:validation.emailInvalid")),
});

export const codeSchema = z.object({
  code: z
    .string()
    .trim()
    .regex(new RegExp(`^\\d{${LOGIN_CODE_LENGTH}}$`), "auth:validation.codeInvalid"),
});

export type EmailForm = z.infer<typeof emailSchema>;
export type CodeForm = z.infer<typeof codeSchema>;
