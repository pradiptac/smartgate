import { SignInScreen } from "@gatepass/mobile-ui";

import { LanguageChoice } from "@/language";

export default function SignIn() {
  return (
    <SignInScreen app="GatePass Security">
      <LanguageChoice />
    </SignInScreen>
  );
}
