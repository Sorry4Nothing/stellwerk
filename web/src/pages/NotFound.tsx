import { ButtonLink, Fehlerseite, useSeitentitel } from '../ui';

export default function NotFound() {
  useSeitentitel('Seite nicht gefunden');
  return (
    <Fehlerseite
      code="404"
      titel="Diese Seite gibt es nicht"
      text="Der Link ist falsch oder veraltet."
      aktionen={
        <>
          <ButtonLink to="/stellen" variante="primaer">Zu den Stellen</ButtonLink>
          <ButtonLink to="/bewerbungen">Zu den Bewerbungen</ButtonLink>
        </>
      }
    />
  );
}
