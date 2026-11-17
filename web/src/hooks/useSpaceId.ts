import { useParams } from "react-router-dom";

// useSpaceId returns the space id from the /s/:spaceId route.
// It returns 0 when the route has no valid space id.
export function useSpaceId(): number {
  const { spaceId } = useParams<{ spaceId: string }>();
  if (spaceId === undefined || !/^[1-9]\d*$/.test(spaceId)) {
    return 0;
  }
  return Number(spaceId);
}
