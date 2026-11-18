import { useParams } from "react-router-dom";

// useUserId returns the user id from the /u/:userId route.
// It returns 0 when the route has no valid user id.
export function useUserId(): number {
  const { userId } = useParams<{ userId: string }>();
  if (userId === undefined || !/^[1-9]\d*$/.test(userId)) {
    return 0;
  }
  return Number(userId);
}
