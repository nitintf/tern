import { MagicLinkEmail, type MagicLinkProps, previewProps } from '../src/magic-link';

export default function SignUp(props: MagicLinkProps) {
  return (
    <MagicLinkEmail
      {...props}
      copy={{
        preview: `Your Tern code is ${props.code}`,
        heading: 'Confirm your email',
        intro: 'Press the button to confirm this is your email and create your Tern account.',
        action: 'Create my account',
        footer: `Someone asked to create a Tern account for ${props.email}. If it wasn't you, ignore this email: no account is created without the link or the code.`,
      }}
    />
  );
}

SignUp.PreviewProps = previewProps;
