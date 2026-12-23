import { MagicLinkEmail, type MagicLinkProps, previewProps } from '../src/magic-link';

export default function SignIn(props: MagicLinkProps) {
  return (
    <MagicLinkEmail
      {...props}
      copy={{
        preview: `Your Tern sign-in code is ${props.code}`,
        heading: 'Sign in to Tern',
        intro: 'Press the button to sign in. No password needed.',
        action: 'Sign in to Tern',
        footer: `Someone asked to sign in to Tern as ${props.email}. If it wasn't you, ignore this email: nobody can sign in without the link or the code.`,
      }}
    />
  );
}

SignIn.PreviewProps = previewProps;
