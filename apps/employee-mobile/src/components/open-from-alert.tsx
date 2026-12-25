import { useQueryClient } from "@tanstack/react-query";
import * as Notifications from "expo-notifications";
import { router } from "expo-router";
import { useEffect } from "react";

import { isId, openVisit } from "@/links";

// While the app is open, an alert shows like any other.
Notifications.setNotificationHandler({
  handleNotification: async () => ({
    shouldShowBanner: true,
    shouldShowList: true,
    shouldPlaySound: false,
    shouldSetBadge: false,
  }),
});

/** Opens what an alert is about, also if somebody had to sign in first. */
export function OpenFromAlert() {
  const queries = useQueryClient();
  const response = Notifications.useLastNotificationResponse();
  useEffect(() => {
    if (!response) return;
    Notifications.clearLastNotificationResponse();
    const { type, booking_id: id } = response.notification.request.content.data ?? {};
    if (isId(id) && type !== "request_for_other") openVisit(id);
    else router.push("/notifications");
  }, [response]);
  useEffect(() => {
    const news = Notifications.addNotificationReceivedListener(() => {
      void queries.invalidateQueries({ queryKey: ["visits"] });
      void queries.invalidateQueries({ queryKey: ["notifications"] });
    });
    // The address of a phone can change while the app runs.
    const moved = Notifications.addPushTokenListener(
      () => void queries.invalidateQueries({ queryKey: ["alerts"] }),
    );
    return () => {
      news.remove();
      moved.remove();
    };
  }, [queries]);
  return null;
}
