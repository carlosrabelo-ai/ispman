FROM freeradius/freeradius-server:latest

COPY docker/freeradius/sql /etc/freeradius/mods-available/sql

RUN ln -sf /etc/freeradius/mods-available/sql /etc/freeradius/mods-enabled/sql \
    && sed -i 's/^[[:space:]]*#[[:space:]]*sql$/\tsql/' /etc/freeradius/sites-available/default \
    && chown -R freerad:freerad /etc/freeradius/mods-available/sql /etc/freeradius/mods-enabled/sql
