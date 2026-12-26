import { Image } from "expo-image";
import { useState } from "react";
import { StyleSheet, Text, View } from "react-native";

import { colors } from "@gatepass/design-tokens";
import { useWords } from "@gatepass/language/react";

/**
 * The photo of a visitor, or their initials. A signed address is new in every answer, so
 * this keeps the one that has loaded. Photos stay in memory and out of the phone's storage.
 */
export function Face({
  person,
  size,
}: {
  person: { full_name: string; photo_url: string | null };
  size: number;
}) {
  const { t } = useWords();
  const [kept, setKept] = useState(person.photo_url);
  const [lost, setLost] = useState(false);
  if (!kept && person.photo_url) setKept(person.photo_url);
  const box = { width: size, height: size, borderRadius: size / 8 };
  if (kept && !lost) {
    return (
      <Image
        source={{ uri: kept }}
        cachePolicy="memory"
        contentFit="cover"
        onError={() => setLost(true)}
        accessibilityLabel={t("Photo of {name}", { name: person.full_name })}
        style={[styles.face, box]}
      />
    );
  }
  const words = person.full_name.split(/\s+/);
  const initials = [words[0], words.length > 1 ? words.at(-1) : ""].map((word) => word?.[0] ?? "");
  return (
    <View aria-hidden style={[styles.face, box]}>
      <Text style={[styles.initials, { fontSize: size / 2.8 }]}>{initials.join("")}</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  face: {
    borderCurve: "continuous",
    alignItems: "center",
    justifyContent: "center",
    backgroundColor: colors.greenSoft,
  },
  initials: { fontWeight: "700", color: colors.greenDark },
});
