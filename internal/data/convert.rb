# Copyright (c) 2026 Michael D Henderson.
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Converts the $Data literal in data.rb to internal/data/data.json.
# See PORTING.md section 5.1. Run from the repository root with the system Ruby:
#
#   ruby internal/data/convert.rb > internal/data/data.json
#
# This was a one-time conversion. data.json is now the source of truth; edit
# it directly. The script is kept as the record of how the JSON was derived,
# and goes when data.rb does.
#
# A plain JSON dump is not enough, because JSON cannot tell a Ruby symbol from
# a string, and two fields mean different things depending on which they hold.
# Everything below that is not a straight copy is one of these rewrites:
#
#   keys ending in "?"            the "?" is dropped (build_small?, build_large?)
#   item :use                     a symbol is a kind and stays in "use";
#                                 a string is a message and moves to "use_msg"
#   item :Autumn, :Winter         folded into "season_mod"
#   terrain :Spring .. :Winter    folded into "descriptions"
#   terrain :search, :dig         a list of {item, odds} or {message, odds},
#                                 in source order; a symbol key is an item and
#                                 a string key is a message
#   skill :prereq => nil          dropped
#   animal :immobile => :true     the symbol :true becomes the boolean true
#   animal :habitats              :hills is dropped from mountain_lion; the
#                                 terrain class is :hill, so it never matched
#                                 anything (PORTING.md section 7)

require 'json'

load 'data.rb'

SEASONS = [:Spring, :Summer, :Autumn, :Winter]

# plain converts symbols to strings throughout and drops "?" from keys.
def plain(value)
  case value
  when Hash
    out = {}
    value.each { |k, v| out[k.to_s.sub(/\?\z/, '')] = plain(v) }
    out
  when Array then value.map { |v| plain(v) }
  when Symbol then value.to_s
  else value
  end
end

# fold_seasons moves the per-season keys of row into one hash under name.
def fold_seasons(row, name)
  folded = {}
  SEASONS.each do |season|
    folded[season.to_s] = row.delete(season) if row.key?(season)
  end
  row[name] = folded unless folded.empty?
end

def odds_list(hash)
  hash.map do |key, odds|
    case key
    when Symbol then { 'item' => key.to_s, 'odds' => odds }
    when String then { 'message' => key, 'odds' => odds }
    else raise "odds key #{key.inspect} is neither a symbol nor a string"
    end
  end
end

out = {}
$Data.each do |table, rows|
  out[table.to_s] = {}
  rows.each do |key, source|
    row = source.dup

    case table
    when :animal
      row[:immobile] = true if row[:immobile] == :true
      row[:habitats] = row[:habitats] - [:hills]
    when :item
      fold_seasons(row, :season_mod)
      if row[:use].kind_of? String
        row[:use_msg] = row.delete(:use)
      end
    when :skill
      row.delete(:prereq) if row[:prereq].nil?
    when :terrain
      fold_seasons(row, :descriptions)
      [:search, :dig].each do |field|
        row[field] = odds_list(row[field]) if row.key?(field)
      end
    end

    out[table.to_s][key.to_s] = plain(row)
  end
end

puts JSON.pretty_generate(out)
