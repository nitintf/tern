import type { ReactElement } from 'react';

import SignIn from '../emails/sign-in';
import SignUp from '../emails/sign-up';

// Every template the API sends, rendered with Go template actions in
// place of values. Names match the Template values in internal/email, and
// the actions match the fields of its data types.
const magicLink = { email: '{{.Email}}', url: '{{.URL}}', code: '{{.Code}}', validMinutes: '{{.ValidMinutes}}' };

export const templates: Record<string, ReactElement> = {
  'sign-in': <SignIn {...magicLink} />,
  'sign-up': <SignUp {...magicLink} />,
};
